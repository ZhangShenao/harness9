# Shell isolation

Check where bash runs for each entry point before choosing Docker, Seatbelt or local execution on macOS.

The embedded SSE console runs a separate server process. Workspace sandbox settings and read-only tools apply only to workspace sessions.

| Entry point | Built-in bash |
|---|---|
| Public Go SDK (`WithDefaultTools`) | Local process. The SDK has no sandbox option. |
| `harness9-server` | Local process. The server registers the same unsandboxed tools. |
| macOS desktop, sandbox setting unset | Docker, unless `SANDBOX_ENABLED=false` (then local). |
| macOS desktop, Seatbelt selected | `sandbox-exec`. |

When the desktop Docker backend is active, bash runs inside a container with capability dropping and resource quotas. The tool interface stays the same.

This is not a security guarantee for SDK or server embeddings. Callers must constrain tools and the work directory themselves.

---

## Why do we need Sandbox?

On the public SDK and `harness9-server`, tools (bash, read_file, etc.) execute directly in the host process, without container-level isolation. The desktop app can add stronger isolation when:

- The Agent executes untrusted code or scripts
- Multiple users share the same machine
- A local workspace needs resource quotas

---

## Quick Start

Sandbox applies to the macOS desktop app (`internal/appservice` → `internal/engine`). Starting `harness9-server` does not enable Docker or Seatbelt.

```bash
# 1. Confirm Docker is running
docker info

# 2. Leave SANDBOX_ENABLED unset (enabled unless explicitly "false")
#    SANDBOX_ENABLED=false runs desktop bash locally.

# 3. Start the desktop app
cd desktop && wails build && open build/bin/harness9.app
```

Once a desktop sandbox is active, the app shows a SandboxBadge (running / starting / failed).

---

## Architecture Design

### Overall Structure

```
internal/sandbox/
├── config.go              # SandboxConfig (read from environment variables)
├── environment.go         # Environment interface
├── local_environment.go   # LocalEnvironment (default when Sandbox is off)
├── docker_environment.go  # DockerEnvironment (docker exec routing)
├── container.go           # Container five-state lifecycle state machine
└── manager.go             # Manager (concurrent Sandbox management)
```

### Environment Interface

```go
type Environment interface {
    RunBash(ctx context.Context, cmd, workDir string) (string, error)
    ReadFile(ctx context.Context, path string) ([]byte, error)
    WriteFile(ctx context.Context, path string, data []byte) error
    ID() string
    Close(ctx context.Context) error
}
```

Two implementations:
- **LocalEnvironment**: process-level. Used when `SANDBOX_ENABLED=false`, and always used by the public SDK and `harness9-server`. Behavior matches the unsandboxed path. On Unix, `RunBash` starts the command in its own process group and kills the whole group on context cancellation or timeout; a normal exit still leaves background processes running. On Windows, cancellation still kills only the direct bash process.
- **DockerEnvironment**: container-level, `bash` commands are routed into the container via `docker exec`, file I/O is shared with the container via bind mount

### Tool Routing

```
LLM issues ToolCall "bash"
  → BashTool.Execute(ctx, args)
      ├── env == nil → exec.Command("bash", "-c", cmd)    [Sandbox off]
      └── env != nil → env.RunBash() → docker exec …      [Sandbox on]
```

File tools (read_file / write_file / edit_file) share the workDir via bind mount, operating directly on the host side, consistent with the in-container view.

git_status / git_diff also run git inside the sandbox through `env.RunBash()`, with the same arguments as on the host. If the sandbox has no git (the default `ubuntu:22.04` image does not include it), they return an error and do not fall back to the host. On a Linux host the container user (root) does not own the bind-mounted repository, so the image's system git config must trust the workspace (`safe.directory`); the container sees only workDir, so a repository whose git directory is outside workDir (a subdirectory workspace, a linked worktree, a submodule) is not found.

list_tree walks directories on the host like the file tools, and asks git which entries `.gitignore` hides through the same sandboxed git path. When that git call fails (no git in the sandbox, or workDir is not a repository), takes longer than 10 s or returns more than 4 MiB, it lists the tree without `.gitignore` filtering and says so in its output; it does not fall back to git on the host.

### Container Lifecycle

```
         Creation request
            ↓
        [Pending]     ← docker run issued, waiting for readiness
            ↓ docker inspect Running=true
        [Running]     ← accepts tool calls
            ↓ Close() / Agent exits
       [Stopping]     ← docker stop -t 5
            ↓
      [Terminated]    ← docker rm completed

   Any state → [Failed]  ← docker command error / timeout
```

### Manager: Concurrent Sandbox Management

```
Manager (singleton)
  ├── Create(ctx, workDir)   → Container + DockerEnvironment
  ├── Destroy(ctx, id)       → stop and remove the specified Container
  ├── DestroyAll(ctx)        → concurrently stop all Containers (called on defer exit)
  ├── ReapOrphans(ctx)       → clean up orphaned containers left over from a crash (called once at startup)
  └── ListAll()              → []SandboxInfo read-only snapshot (data source for the desktop SandboxBadge)
```

---

## Security Hardening

Every container is started with the following parameters, following the HermesAgent DockerEnvironment security standard as a reference:

| Parameter | Value | Purpose |
|------|-----|------|
| `--cap-drop all` | — | Drop all Linux Capabilities |
| `--cap-add DAC_OVERRIDE` | — | File permission bypass (needed for package manager writes) |
| `--cap-add SETUID` | — | Allow apt-get to drop privileges to the `_apt` user |
| `--cap-add SETGID` | — | Allow apt-get to switch groups (works together with SETUID) |
| `--security-opt no-new-privileges:true` | — | Disallow setuid privilege escalation |
| `--pids-limit` | 256 | Prevent fork bombs |
| `--tmpfs /tmp` | 256m,nosuid,noexec,nodev | Temp directory isolation |
| bind mount | `workDir` | Host and container share the working directory |

---

## Concurrent Isolation Model

Every Agent (including Sub-Agents) has its own independent Sandbox container:

```
main agent Sandbox (main)
  ├── workDir bind mount
  └── independent process space, independent tmpfs

Sub-Agent A Sandbox (sub-1)           ← Created when the task starts, destroyed when it ends
Sub-Agent B Sandbox (sub-2)           ← independent container, does not affect others
```

**Security constraint**: a Sub-Agent's Sandbox inherits the parent Manager's configuration (same image, same resource limits) and cannot escalate privileges.

---

## Desktop SandboxBadge

When there are active Sandboxes, the desktop app shows a SandboxBadge for running, starting, stopped, or failed states. The status comes from `Manager.ListAll()`, with a visible degradation notice on failure.

---

## Seatbelt Backend (macOS Native Sandbox)

Besides Docker, harness9 ships a macOS-native Seatbelt backend (`internal/sandbox/seatbelt.go`, following OpenAI Codex's macOS sandbox approach): every `RunBash` spawns the child via `sandbox-exec -p <profile>` under a **deny-by-default** profile — no container lifecycle, no daemon dependency, instant start. `sandbox-exec` also runs in its own process group, and context cancellation or timeout kills the whole group.

Two policy tiers:

| Tier | Writes | Network | Use case |
|------|--------|---------|----------|
| `read-only` | fully read-only | denied | read-only exploration, code review tasks |
| `workspace-write` (default) | workDir / TMPDIR / ~/.harness9 writable (symlinks resolved) | allowed | regular coding tasks |

```go
env := sandbox.NewSeatbeltEnvironment(workDir, sandbox.SeatbeltWorkspaceWrite)
```

The positioning is a behavior guardrail, not an adversarial security boundary (same wording as `SANDBOX_BLOCKED_HOSTS`); use the Docker backend where hard isolation is required. The desktop client uses Seatbelt only when that backend is selected in settings. An unset sandbox setting follows the Docker path. See [Desktop App](desktop-app.md).

---

## bubblewrap Backend (Linux Native Sandbox)

`internal/sandbox/bwrap_linux.go` runs every `RunBash` under [bubblewrap](https://github.com/containers/bubblewrap): the whole filesystem is mounted read-only and the command gets its own mount, PID, IPC and UTS namespaces. There is no container and no daemon. The policy tiers match Seatbelt:

| Tier | Writes | Network |
|------|--------|---------|
| `read-only` | none; `/run` is hidden so control sockets such as `docker.sock` are not reachable there | denied |
| `workspace-write` (default) | workDir / TMPDIR / `~/.harness9` (only if it exists) | allowed |

Select it with `SANDBOX_BACKEND=bwrap` (used when the settings file names no backend) or `sandbox_backend: "bwrap"` in settings. It applies to the same entry point as the other backends (`internal/appservice`); `harness9-server` and the public SDK still run bash unsandboxed.

```go
env, err := sandbox.NewBwrapEnvironment(ctx, workDir, sandbox.BwrapWorkspaceWrite)
```

The constructor does a trial run and returns `ErrBwrapUnavailable` when `bwrap` is missing or unprivileged user namespaces are restricted (for example by AppArmor on Ubuntu 24.04). The app then runs bash locally and shows the degraded badge with the reason.

The workspace path is resolved once, when the environment is created. `RunBash` returns `ErrBwrapWorkDirChanged` if the configured path now points elsewhere or the directory was replaced. Restart harness9 after moving a workspace on purpose. The check runs before each command; it does not protect against a background process that swaps a parent directory between the check and the mount.

Like Seatbelt, this is a behavior guardrail, not a security boundary: the whole filesystem stays readable and Unix sockets outside `/run` remain reachable.

---

## Configuration Parameters

| Environment Variable | Default | Description |
|---------|--------|------|
| `SANDBOX_ENABLED` | enabled unless set to `false` | Whether the desktop Docker backend may start. Does not sandbox the public SDK or `harness9-server`. |
| `SANDBOX_IMAGE` | `ubuntu:22.04` | Container image |
| `SANDBOX_CPUS` | `1.0` | CPU limit (docker --cpus) |
| `SANDBOX_MEMORY` | `512m` | Memory limit (docker --memory) |

Set in the `.env` file:

```bash
SANDBOX_ENABLED=true
SANDBOX_IMAGE=ubuntu:22.04
SANDBOX_MEMORY=1g
```

---

## Orphaned Container Reclamation

harness9 tags all managed containers with `label=harness9=1`. If the process crashes unexpectedly, leftover containers are automatically cleaned up by `Manager.ReapOrphans()` on the next startup:

```bash
# Equivalent operation (executed internally by harness9)
docker ps -a --filter label=harness9=1 --filter status=exited --format {{.ID}} | xargs docker rm
```

---

## Implementation References

The Sandbox system draws on best practices from mainstream frameworks:

| Framework | What was borrowed |
|------|--------|
| HermesAgent | Docker security hardening parameters (cap-drop/no-new-privileges/pids-limit/tmpfs), orphaned container reclamation |
| OpenHarness | path_validator path validation |
| OpenSandbox | Seven-state lifecycle model (simplified to five states), execd communication pattern (simplified to docker exec) |

See the [Sandbox System Design Spec](https://github.com/ZhangShenao/harness9/blob/master/docs/%E8%AE%BE%E8%AE%A1%E8%A7%84%E6%A0%BC/2026-06-05-sandbox-design.md) and the [Research Report](https://github.com/ZhangShenao/harness9/blob/master/docs/%E6%8A%80%E6%9C%AF%E8%B0%83%E7%A0%94/sandbox-design-research.md) for more detail.
