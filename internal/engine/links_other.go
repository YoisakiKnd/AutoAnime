//go:build !unix

package engine

import "os"

func linked(os.FileInfo) bool { return false }
