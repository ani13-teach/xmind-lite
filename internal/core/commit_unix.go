//go:build !windows

package core

import "os"

func commitFile(from, to string, replace bool) error {
	if replace {
		return os.Rename(from, to)
	}
	if e := os.Link(from, to); e != nil {
		return e
	}
	// Destination already committed; a failed cleanup must not be reported as a
	// failed save. The caller also removes its own temporary file.
	_ = os.Remove(from)
	return nil
}
