//go:build !unix && !windows

package engine

import "os"

func linked(*os.File, os.FileInfo) bool { return false }
