//go:build unix

package engine

import (
	"os"
	"syscall"
)

func linked(_ *os.File, stat os.FileInfo) bool { return stat.Sys().(*syscall.Stat_t).Nlink != 1 }
