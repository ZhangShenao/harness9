package appservice

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ZhangShenao/harness9/v2/internal/engine"
)

// Settings 是桌面端的用户偏好，持久化到 ~/.harness9/desktop/settings.json。
//
// 生效时机：
//   - PermissionMode：下一次会话栈构建（新建/打开会话）时生效——engine 按栈粒度构建；
//   - Model / SandboxBackend：重启 App 后生效（provider 与沙箱是跨会话共享的长生命周期资源）。
//
// API Key 等敏感信息不进本文件（沿用 .env / 系统环境变量，遵循项目安全约束 6.6）。
type Settings struct {
	// Model 模型名（对应 Config.Model）。
	Model string `json:"model,omitempty"`
	// PermissionMode 权限模式：default / auto_approve / read_only / bypass_all。
	PermissionMode string `json:"permission_mode,omitempty"`
	// SandboxBackend 沙箱后端：docker / seatbelt / bwrap / off。
	SandboxBackend string `json:"sandbox_backend,omitempty"`
	// RecentWorkDirs 最近打开的工作目录（新任务选择器展示）。
	RecentWorkDirs []string `json:"recent_workdirs,omitempty"`
}

// SettingsPath 返回设置文件路径（<home>/.harness9/desktop/settings.json）。
func SettingsPath(homeDir string) string {
	return filepath.Join(homeDir, ".harness9", "desktop", "settings.json")
}

// LoadSettings 读取设置；文件不存在时返回零值设置而非错误（首次启动）。
func LoadSettings(homeDir string) (Settings, error) {
	data, err := os.ReadFile(SettingsPath(homeDir))
	if err != nil {
		if os.IsNotExist(err) {
			return Settings{}, nil
		}
		return Settings{}, fmt.Errorf("读取设置：%w", err)
	}
	var st Settings
	if err := json.Unmarshal(data, &st); err != nil {
		return Settings{}, fmt.Errorf("解析设置：%w", err)
	}
	return st, nil
}

func validateSettings(st Settings) (engine.PermissionMode, error) {
	switch st.SandboxBackend {
	case "", "docker", "seatbelt", "bwrap", "off":
		return permissionModeFromString(st.PermissionMode)
	default:
		return 0, fmt.Errorf("非法的沙箱后端: %s", st.SandboxBackend)
	}
}

// SaveSettings 原子写入设置（0600，父目录 0700）。
func SaveSettings(homeDir string, st Settings) error {
	if _, err := validateSettings(st); err != nil {
		return err
	}
	path := SettingsPath(homeDir)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("创建设置目录：%w", err)
	}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化设置：%w", err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("写入设置：%w", err)
	}
	return os.Rename(tmp, path)
}

// GetSettings returns saved preferences. The running provider and sandbox stay unchanged.
func (s *Service) GetSettings() Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.preferences
}

func (s *Service) SaveSettings(st Settings) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	mode, err := validateSettings(st)
	if err != nil {
		return "", err
	}
	st.PermissionMode = permissionModeToString(mode)
	disk, err := LoadSettings(s.cfg.HomeDir)
	if err != nil {
		return "", err
	}
	st.RecentWorkDirs = mergeRecent(append(st.RecentWorkDirs, disk.RecentWorkDirs...), 10)
	if err := SaveSettings(s.cfg.HomeDir, st); err != nil {
		return "", err
	}
	st.RecentWorkDirs = nil
	var hints []string
	if st.Model != s.preferences.Model || st.SandboxBackend != s.cfg.SandboxBackend {
		hints = append(hints, "模型和沙箱设置在重启应用后生效")
	}
	if s.stack != nil && mode != s.stack.mode {
		hints = append(hints, "权限模式在新建或重新打开会话后生效")
	}
	s.preferences = st
	return strings.Join(hints, "。"), nil
}

// AddRecentWorkDir 记录一次工作目录选择。
func (s *Service) AddRecentWorkDir(dir string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := LoadSettings(s.cfg.HomeDir)
	if err != nil {
		return
	}
	st.RecentWorkDirs = mergeRecent(append([]string{dir}, st.RecentWorkDirs...), 10)
	_ = SaveSettings(s.cfg.HomeDir, st)
}

// permissionModeToString / permissionModeFromString 是 PermissionMode 与
// 设置文件字符串的互转（设置文件用 snake_case 稳定契约，不暴露 Go 枚举）。
func permissionModeToString(m engine.PermissionMode) string {
	switch m {
	case engine.PermissionModeAutoApprove:
		return "auto_approve"
	case engine.PermissionModeReadOnly:
		return "read_only"
	case engine.PermissionModeBypassAll:
		return "bypass_all"
	default:
		return "default"
	}
}

func permissionModeFromString(s string) (engine.PermissionMode, error) {
	switch s {
	case "", "default":
		return engine.PermissionModeDefault, nil
	case "auto_approve":
		return engine.PermissionModeAutoApprove, nil
	case "read_only":
		return engine.PermissionModeReadOnly, nil
	case "bypass_all":
		return engine.PermissionModeBypassAll, nil
	default:
		return engine.PermissionModeDefault, fmt.Errorf("非法的权限模式: %s", s)
	}
}

// mergeRecent 去重保序并截断到 max 条。
func mergeRecent(dirs []string, max int) []string {
	seen := make(map[string]bool, len(dirs))
	out := make([]string, 0, len(dirs))
	for _, d := range dirs {
		if d == "" || seen[d] {
			continue
		}
		seen[d] = true
		out = append(out, d)
		if len(out) >= max {
			break
		}
	}
	return out
}
