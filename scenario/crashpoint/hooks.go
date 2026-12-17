// Package crashpoint supplies wrappers for Everett's prepared source only.
// GoSim gives each machine its own package globals.
package crashpoint

import "os"

var observe func(string, string)

// Install sets the observer before the node starts application goroutines.
func Install(hook func(string, string)) { observe = hook }

func success(site, op string, err error) {
	if err == nil && observe != nil {
		observe(site, op)
	}
}

// Wrap the callee, so defer, go, multi-value arguments and receiver evaluation
// retain Go's normal evaluation order.
func Write(site string, f func([]byte) (int, error)) func([]byte) (int, error) {
	return func(b []byte) (int, error) {
		n, err := f(b)
		if n > 0 {
			success(site, "Write", err)
		}
		return n, err
	}
}

func WriteString(site string, f func(string) (int, error)) func(string) (int, error) {
	return func(b string) (int, error) {
		n, err := f(b)
		if n > 0 {
			success(site, "WriteString", err)
		}
		return n, err
	}
}

func WriteAt(site string, f func([]byte, int64) (int, error)) func([]byte, int64) (int, error) {
	return func(b []byte, off int64) (int, error) {
		n, err := f(b, off)
		if n > 0 {
			success(site, "WriteAt", err)
		}
		return n, err
	}
}

func Sync(site string, f func() error) func() error {
	return func() error { err := f(); success(site, "Sync", err); return err }
}

func Truncate(site string, f func(int64) error) func(int64) error {
	return func(size int64) error { err := f(size); success(site, "Truncate", err); return err }
}

func Rename(site string, f func(string, string) error) func(string, string) error {
	return func(a, b string) error { err := f(a, b); success(site, "Rename", err); return err }
}

func Remove(site string, f func(string) error) func(string) error {
	return func(path string) error { err := f(path); success(site, "Remove", err); return err }
}

func Mkdir(site string, f func(string, os.FileMode) error) func(string, os.FileMode) error {
	return func(path string, mode os.FileMode) error {
		err := f(path, mode)
		success(site, "Mkdir", err)
		return err
	}
}

func Create(site string, f func(string) (*os.File, error)) func(string) (*os.File, error) {
	return func(path string) (*os.File, error) {
		file, err := f(path)
		success(site, "Create", err)
		return file, err
	}
}

func WriteFile(site string, f func(string, []byte, os.FileMode) error) func(string, []byte, os.FileMode) error {
	return func(path string, data []byte, mode os.FileMode) error {
		err := f(path, data, mode)
		success(site, "WriteFile", err)
		return err
	}
}
