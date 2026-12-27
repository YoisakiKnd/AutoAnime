//go:build !js

package ui

import (
	"os"
	"path/filepath"
)

// Only the appearance is persisted. Never write NAS addresses or passwords.
func readDark() bool {
	dir, err := os.UserConfigDir()
	if err != nil {
		return false
	}
	fi, err := os.Lstat(filepath.Join(dir, "AutoAnime", "appearance-dark.flag"))
	return err == nil && fi.Mode().IsRegular()
}
func rememberDark(dark bool) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return
	}
	dir = filepath.Join(dir, "AutoAnime")
	if err = os.MkdirAll(dir, 0700); err != nil {
		return
	}
	file := filepath.Join(dir, "appearance-dark.flag")
	if !dark {
		_ = os.Remove(file)
		return
	}
	if f, err := os.OpenFile(file, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600); err == nil {
		f.Close()
	}
}
