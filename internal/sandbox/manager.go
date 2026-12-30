package sandbox

import (
	"context"
	"crypto/rand"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/ZhangShenao/harness9/v2/internal/logfmt"
)

// SandboxInfo is a read-only snapshot of a sandbox's state, returned by
// Manager.ListAll for UI display.
type SandboxInfo struct {
	ID       string // Sandbox UUID
	DockerID string // Short 12-character Docker container ID
	State    ContainerState
	WorkDir  string
	Image    string
}

// Manager manages the lifecycle of all active Docker sandboxes and serves as
// the single source of truth for the sandbox subsystem. All exported methods
// are safe for concurrent use.
type Manager struct {
	containers map[string]*Container
	mu         sync.RWMutex
	cfg        SandboxConfig
	onUpdate   func([]SandboxInfo)
	// runnerFactory allows tests to inject a mock cmdRunner; nil uses realCmdRunner.
	runnerFactory func(id, workDir string, cfg SandboxConfig) cmdRunner
	// daemonRunner probes the Docker daemon via docker info; tests may inject a mock.
	daemonRunner cmdRunner
}

// NewManager creates a new sandbox Manager with the given configuration.
func NewManager(cfg SandboxConfig) *Manager {
	return &Manager{
		containers:   make(map[string]*Container),
		cfg:          cfg,
		daemonRunner: realCmdRunner,
	}
}

// WithUpdateNotify registers a state-change callback invoked whenever the set
// of active sandboxes changes. It should be called before the first Create and
// is safe for concurrent use.
func (m *Manager) WithUpdateNotify(fn func([]SandboxInfo)) {
	m.mu.Lock()
	m.onUpdate = fn
	m.mu.Unlock()
}

// Create starts an isolated Docker sandbox for an agent and returns its
// Environment.
func (m *Manager) Create(ctx context.Context, workDir string) (Environment, error) {
	id := generateID()

	run := cmdRunner(realCmdRunner)
	if m.runnerFactory != nil {
		run = m.runnerFactory(id, workDir, m.cfg)
	}

	c := newContainer(id, workDir, m.cfg, run)
	if err := c.Start(ctx); err != nil {
		return nil, fmt.Errorf("sandbox: 启动容器失败：%w", err)
	}

	env := newDockerEnvironment(c.DockerID(), id, workDir, run)

	// Run optional bootstrap command once after the container is ready using its
	// own longer timeout budget. Fail-open: errors are logged without blocking
	// sandbox creation.
	if cmd := strings.TrimSpace(m.cfg.BootstrapCmd); cmd != "" {
		m.runBootstrap(env, cmd, workDir)
	}

	m.mu.Lock()
	m.containers[id] = c
	m.mu.Unlock()

	m.notify()
	return env, nil
}

// CreateWithRetry ensures the Docker daemon is reachable and then creates a
// sandbox, retrying once on failure. This is intended for process startup
// where cold starts on Docker Desktop (such as initial VirtioFS mounts) can
// cause an occasional first-attempt timeout.
func (m *Manager) CreateWithRetry(ctx context.Context, workDir string) (Environment, error) {
	if err := ensureDaemonReady(ctx, m.daemonRunner); err != nil {
		return nil, fmt.Errorf("sandbox: %w", err)
	}

	env, firstErr := m.Create(ctx, workDir)
	if firstErr == nil {
		return env, nil
	}

	log.Print(logfmt.FormatMsg("sandbox", fmt.Sprintf("首次创建失败，重试一次: %v", firstErr)))
	env, retryErr := m.Create(ctx, workDir)
	if retryErr != nil {
		return nil, fmt.Errorf("sandbox: 重试后仍创建失败（首次错误: %v）: %w", firstErr, retryErr)
	}
	return env, nil
}

// runBootstrap runs the one-time initialization command under BootstrapTimeout
// (fail-open).
func (m *Manager) runBootstrap(env Environment, cmd, workDir string) {
	timeout := m.cfg.BootstrapTimeout
	if timeout <= 0 {
		timeout = 10 * time.Minute
	}
	log.Print(logfmt.FormatMsg("sandbox", fmt.Sprintf("执行 bootstrap（超时 %s）: %s", timeout, cmd)))
	bootCtx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	// DockerEnvironment.RunBash converts non-zero exits into output text and
	// returns a nil error, so any non-nil error here is logged only.
	if _, err := env.RunBash(bootCtx, cmd, workDir); err != nil {
		log.Print(logfmt.FormatMsg("sandbox", fmt.Sprintf("bootstrap 出错（fail-open，继续）: %v", err)))
	}
}

// Destroy stops and removes the sandbox with the given ID. It returns nil if
// the ID is not found.
func (m *Manager) Destroy(ctx context.Context, id string) error {
	m.mu.Lock()
	c, ok := m.containers[id]
	if ok {
		delete(m.containers, id)
	}
	m.mu.Unlock()

	if !ok {
		return nil
	}
	err := c.Stop(ctx)
	m.notify()
	return err
}

// DestroyAll concurrently stops and removes all active sandboxes. Call it via
// defer on process exit.
func (m *Manager) DestroyAll(ctx context.Context) {
	m.mu.Lock()
	cs := make([]*Container, 0, len(m.containers))
	for _, c := range m.containers {
		cs = append(cs, c)
	}
	m.containers = make(map[string]*Container)
	m.mu.Unlock()

	var wg sync.WaitGroup
	for _, c := range cs {
		wg.Add(1)
		c := c
		go func() {
			defer wg.Done()
			_ = c.Stop(ctx)
		}()
	}
	wg.Wait()
	m.notify()
}

// ReapOrphans removes orphaned containers labeled harness9=1 in any state left
// behind by earlier crashes or SIGKILL exits, while skipping containers owned
// by this Manager instance.
func (m *Manager) ReapOrphans(ctx context.Context) error {
	out, err := realCmdRunner(ctx,
		"ps", "-a",
		"--filter", "label=harness9=1",
		"--format", "{{.ID}}",
	)
	if err != nil {
		return fmt.Errorf("sandbox: 列出孤儿容器失败：%w", err)
	}
	ids := strings.Fields(out)
	if len(ids) == 0 {
		return nil
	}

	// Collect short 12-character IDs of containers owned by this Manager so
	// they are skipped and not removed.
	m.mu.RLock()
	owned := make(map[string]bool, len(m.containers))
	for _, c := range m.containers {
		c.mu.RLock()
		if c.dockerID != "" {
			owned[shortDockerID(c.dockerID)] = true
		}
		c.mu.RUnlock()
	}
	m.mu.RUnlock()

	var toClean []string
	for _, id := range ids {
		if !owned[id] {
			toClean = append(toClean, id)
		}
	}
	if len(toClean) == 0 {
		return nil
	}
	log.Print(logfmt.FormatMsg("sandbox", fmt.Sprintf("发现 %d 个孤儿容器，正在清理...", len(toClean))))
	for _, id := range toClean {
		if _, err := realCmdRunner(ctx, "rm", "-f", id); err != nil {
			log.Print(logfmt.FormatMsg("sandbox", fmt.Sprintf("清理孤儿容器 %s 失败: %v", id, err)))
		}
	}
	return nil
}

// ListAll returns a thread-safe, read-only snapshot of all active sandboxes.
func (m *Manager) ListAll() []SandboxInfo {
	m.mu.RLock()
	defer m.mu.RUnlock()

	infos := make([]SandboxInfo, 0, len(m.containers))
	// Lock order: Manager.mu (RLock) -> Container.mu (RLock); never invert.
	for _, c := range m.containers {
		c.mu.RLock()
		infos = append(infos, SandboxInfo{
			ID:       c.id,
			DockerID: shortDockerID(c.dockerID),
			State:    c.state,
			WorkDir:  c.workDir,
			Image:    c.cfg.Image,
		})
		c.mu.RUnlock()
	}
	return infos
}

func (m *Manager) notify() {
	// Read fn under the read lock and invoke it after releasing the lock so fn
	// cannot deadlock if it re-enters Manager.
	m.mu.RLock()
	fn := m.onUpdate
	m.mu.RUnlock()
	if fn != nil {
		fn(m.ListAll())
	}
}

// generateID generates a 16-character hex sandbox ID using crypto/rand.
func generateID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		panic(fmt.Sprintf("sandbox: crypto/rand 读取失败: %v", err))
	}
	return fmt.Sprintf("%x", b)
}

// shortDockerID returns the first 12 characters of a Docker container ID for
// display.
func shortDockerID(id string) string {
	if len(id) > 12 {
		return id[:12]
	}
	return id
}
