// Package lock serializes operations that share one browser session (one cb
// tab). A tab can run only one multi-step operation at a time; without this,
// Terraform's parallel graph walk (default -parallelism=10) would interleave
// different resources' steps on the same tab and corrupt live settings.
//
// Acquire locks per session key both in-process (a mutex, covering one
// `terraform apply`) and cross-process (an advisory file lock, covering two
// concurrent runs against the same session). The file lock is real on unix and
// a no-op elsewhere (see flock_unix.go / flock_other.go).
package lock

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"sync"
)

var (
	registry   sync.Mutex
	perSession = map[string]*sync.Mutex{}
)

// Acquire blocks until the session key is held, then returns a release func
// that unwinds the cross-process and in-process locks in that order. An empty
// key still locks (under a shared name) so operations never run unserialized.
func Acquire(session string) (func(), error) {
	if session == "" {
		session = "_default"
	}
	registry.Lock()
	m, ok := perSession[session]
	if !ok {
		m = &sync.Mutex{}
		perSession[session] = m
	}
	registry.Unlock()

	m.Lock() // in-process: one apply's parallel walk
	releaseFile, err := flock(lockPath(session))
	if err != nil {
		m.Unlock()
		return nil, err
	}
	return func() {
		releaseFile()
		m.Unlock()
	}, nil
}

func lockPath(session string) string {
	sum := sha256.Sum256([]byte(session))
	return filepath.Join(os.TempDir(), "tpb-"+hex.EncodeToString(sum[:8])+".lock")
}
