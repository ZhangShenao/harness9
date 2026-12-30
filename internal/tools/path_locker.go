package tools

import (
	"path/filepath"
	"sync"
)

// pathLock pairs a per-path RWMutex with a reference count so unused entries
// are evicted from pathLocks once ref reaches zero.
type pathLock struct {
	rw  *sync.RWMutex
	ref int
}

var (
	pathLocksMu sync.Mutex
	pathLocks   = make(map[string]*pathLock) // key: filepath.Clean(path)
)

// getOrCreatePathLock returns the pathLock for path and increments its
// reference count. Callers must pair it with releasePathLock.
func getOrCreatePathLock(path string) *pathLock {
	normalized := filepath.Clean(path)

	pathLocksMu.Lock()
	l, ok := pathLocks[normalized]
	if !ok {
		l = &pathLock{rw: &sync.RWMutex{}}
		pathLocks[normalized] = l
	}
	l.ref++
	pathLocksMu.Unlock()

	return l
}

// releasePathLock decrements the reference count for path and deletes the
// entry from pathLocks when it reaches zero.
func releasePathLock(path string, l *pathLock) {
	normalized := filepath.Clean(path)

	pathLocksMu.Lock()
	l.ref--
	if l.ref == 0 {
		delete(pathLocks, normalized)
	}
	pathLocksMu.Unlock()
}

// RLockPath acquires a shared read lock for path and returns an unlock
// function that must be called when finished:
//
//	unlock := RLockPath(path)
//	defer unlock()
func RLockPath(path string) func() {
	l := getOrCreatePathLock(path)
	l.rw.RLock()
	return func() {
		l.rw.RUnlock()
		releasePathLock(path, l)
	}
}

// LockPath acquires an exclusive write lock for path and returns an unlock
// function that must be called when finished:
//
//	unlock := LockPath(path)
//	defer unlock()
func LockPath(path string) func() {
	l := getOrCreatePathLock(path)
	l.rw.Lock()
	return func() {
		l.rw.Unlock()
		releasePathLock(path, l)
	}
}
