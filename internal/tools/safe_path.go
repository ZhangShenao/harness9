package tools

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// hardSensitivePaths lists credential directory prefixes that are always denied
// regardless of workDir.
var hardSensitivePaths = buildSensitivePaths()

func buildSensitivePaths() []string {
	home, err := os.UserHomeDir()
	if err != nil {
		// Return an empty list if the home directory cannot be resolved.
		return nil
	}
	return []string{
		filepath.Join(home, ".ssh"),
		filepath.Join(home, ".aws"),
		filepath.Join(home, ".kube"),
		filepath.Join(home, ".gnupg"),
		filepath.Join(home, ".netrc"),
		filepath.Join(home, ".config", "gcloud"),
	}
}

// isSensitivePath reports whether absPath falls under a protected credential path.
func isSensitivePath(absPath string) bool {
	for _, prefix := range hardSensitivePaths {
		if absPath == prefix || strings.HasPrefix(absPath, prefix+string(os.PathSeparator)) {
			return true
		}
	}
	return false
}

// safePath resolves inputPath against workDir and verifies that the resulting
// absolute path stays within workDir and outside hardSensitivePaths.
func safePath(workDir, inputPath string) (string, error) {
	cleanWorkDir := filepath.Clean(workDir)

	// Clean absolute paths directly instead of joining them with workDir,
	// which would double the workDir prefix when inputPath is already absolute.
	var absPath string
	if filepath.IsAbs(inputPath) {
		absPath = filepath.Clean(inputPath)
	} else {
		var err error
		absPath, err = filepath.Abs(filepath.Join(cleanWorkDir, inputPath))
		if err != nil {
			return "", fmt.Errorf("解析路径失败：%w", err)
		}
	}

	// Compare against cleanWorkDir + separator so sibling prefixes such as
	// "/project-evil" cannot match "/project".
	if !strings.HasPrefix(absPath, cleanWorkDir+string(os.PathSeparator)) && absPath != cleanWorkDir {
		return "", fmt.Errorf("路径 '%s' 超出工作区范围", inputPath)
	}

	if isSensitivePath(absPath) {
		return "", fmt.Errorf("路径 '%s' 是受保护的敏感路径，禁止访问", inputPath)
	}

	return absPath, nil
}
