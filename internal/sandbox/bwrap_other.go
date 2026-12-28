//go:build !linux

package sandbox

import (
	"context"
	"fmt"
)

// NewBwrapEnvironment 在非 Linux 系统上总是返回 ErrBwrapUnavailable。
func NewBwrapEnvironment(_ context.Context, _ string, _ BwrapPolicy) (*BwrapEnvironment, error) {
	return nil, fmt.Errorf("%w：仅支持 Linux", ErrBwrapUnavailable)
}

// RunBash 在非 Linux 系统上不可用。
func (e *BwrapEnvironment) RunBash(_ context.Context, _, _ string) (string, error) {
	return "", fmt.Errorf("%w：仅支持 Linux", ErrBwrapUnavailable)
}
