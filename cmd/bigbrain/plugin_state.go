package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/unix"
)

func (b binding) sessionFile(dir, kind string) string {
	return filepath.Join(dir, kind+"-"+stateKey(b.Database, b.Scope, b.Workspace, b.Session, b.Agent)+".json")
}

func (b binding) handoffPointer(dir string) string {
	return filepath.Join(dir, "latest-"+stateKey(b.Database, b.Scope)+".json")
}

func readState[T any](path string) (T, error) {
	var v T
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return v, nil
	}
	if err != nil {
		return v, err
	}
	err = json.Unmarshal(data, &v)
	return v, err
}

// Never hold this lock across daemon requests. Readers see complete files after rename.
func updateState[T any](ctx context.Context, path string, change func(*T) error) error {
	return updateStateWithReader(ctx, path, readState[T], change)
}

func updateStateWithReader[T any](ctx context.Context, path string, read func(string) (T, error), change func(*T) error) error {
	return withStateLock(ctx, path, func() error {
		v, err := read(path)
		if err != nil {
			return err
		}
		if err = change(&v); err != nil {
			return err
		}
		return writeState(path, v)
	})
}

func withStateLock(ctx context.Context, path string, fn func() error) error {
	lock, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer lock.Close()
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		err = unix.Flock(int(lock.Fd()), unix.LOCK_EX|unix.LOCK_NB)
		if err == nil {
			break
		}
		if !errors.Is(err, unix.EWOULDBLOCK) {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(5 * time.Millisecond):
		}
	}
	return fn()
}

func writeState(path string, v any) error {
	return replaceState(path, v, os.Rename)
}

func replaceState(path string, v any, rename func(string, string) error) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".pending-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(v)
	if err == nil {
		err = f.Sync()
	}
	cerr := f.Close()
	if err != nil {
		return err
	}
	if cerr != nil {
		return cerr
	}
	if err = rename(f.Name(), path); err != nil {
		return err
	}
	dir, err := os.Open(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}
