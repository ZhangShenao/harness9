//go:build !linux

package sandbox

import (
	"context"
	"fmt"
)

// NewBwrapEnvironment always returns ErrBwrapUnavailable on non-Linux systems.
func NewBwrapEnvironment(_ context.Context, _ string, _ BwrapPolicy) (*BwrapEnvironment, error) {
	return nil, fmt.Errorf("%w：仅支持 Linux", ErrBwrapUnavailable)
}

// RunBash is unavailable on non-Linux systems and always returns
// ErrBwrapUnavailable.
func (e *BwrapEnvironment) RunBash(_ context.Context, _, _ string) (string, error) {
	return "", fmt.Errorf("%w：仅支持 Linux", ErrBwrapUnavailable)
}
