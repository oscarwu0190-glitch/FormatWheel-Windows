//go:build !windows

package main

import (
	"errors"
	"os"
)

func commitNoReplace(temp, dest string) error {
	st, e := os.Stat(temp)
	if e != nil {
		return e
	}
	if st.IsDir() {
		// Non-Windows development QA. Windows publication uses MoveFileW
		// (no replace). Refuse an existing target before moving the stage.
		if _, e := os.Lstat(dest); e == nil {
			return os.ErrExist
		} else if !os.IsNotExist(e) {
			return e
		}
		return os.Rename(temp, dest)
	}
	if e = os.Link(temp, dest); e != nil {
		return e
	}
	if e = os.Remove(temp); e != nil && !errors.Is(e, os.ErrNotExist) {
		return nil
	}
	return nil
}
