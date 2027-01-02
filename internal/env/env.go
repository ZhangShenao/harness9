// Package env 提供基于 .env 文件的环境变量配置加载能力。
// 在程序启动时调用 Load 即可从项目根目录的 .env 文件读取键值对并注入到进程环境变量中，
// 只有在进程环境中完全未定义的变量才会被设置；已存在的变量（包括值为空字符串的变量）不会被覆盖。
//
// 配置文件格式：
//
//	# 注释行
//	KEY=VALUE
//	EMPTY_VALUE=
//	# 引号值会自动去除
//	QUOTED="hello world"
package env

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

// Load 从指定路径的 .env 文件读取配置并设置为环境变量。
// 只有在进程环境中完全未定义的变量才会被设置；已存在的变量（包括值为空字符串的变量）不会被覆盖。
// 如果文件不存在，返回 nil（非错误），使程序可以在没有 .env 文件时仍正常运行。
func Load(filePath string) error {
	_, err := LoadScoped(filePath)
	return err
}

// LoadScoped tracks only the keys added by this file. The desktop serializes
// workspace changes and releases the previous scope before loading the next.
func LoadScoped(filePath string) (func(), error) {
	added := map[string]string{}
	release := func() {
		for k, v := range added {
			if current, ok := os.LookupEnv(k); ok && current == v {
				_ = os.Unsetenv(k)
			}
			delete(added, k)
		}
	}
	if err := load(filePath, added); err != nil {
		release()
		return nil, err
	}
	return release, nil
}

func load(filePath string, added map[string]string) error {
	f, err := os.Open(filePath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("open env file: %w", err)
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	lineNum := 0
	for scanner.Scan() {
		lineNum++
		line := strings.TrimSpace(scanner.Text())

		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		key, value, ok := parseLine(line)
		if !ok {
			continue
		}

		if _, exists := os.LookupEnv(key); !exists {
			if err := os.Setenv(key, value); err != nil {
				return fmt.Errorf("set env %s at line %d: %w", key, lineNum, err)
			}
			added[key] = value
		}
	}

	if err := scanner.Err(); err != nil {
		return fmt.Errorf("read env file: %w", err)
	}

	return nil
}

// parseLine 解析单行 KEY=VALUE 格式，返回键、值和是否有效。
// 支持：去除引号、去除前后空白、跳过无等号的行。
func parseLine(line string) (string, string, bool) {
	idx := strings.Index(line, "=")
	if idx < 0 {
		return "", "", false
	}

	key := strings.TrimSpace(line[:idx])
	if key == "" {
		return "", "", false
	}

	value := strings.TrimSpace(line[idx+1:])

	value = unquote(value)

	return key, value, true
}

// unquote 去除值两端成对匹配的引号。仅当首尾引号字符一致（同为 " 或同为 '）时才去除，
// 避免误删除不匹配的引号。
func unquote(s string) string {
	if len(s) >= 2 {
		if (s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'') {
			return s[1 : len(s)-1]
		}
	}
	return s
}
