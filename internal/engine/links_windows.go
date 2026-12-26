package engine

import (
	"os"
	"runtime"
	"syscall"
)

// FileInfo.Sys on Windows lacks a link count. Inspect the pinned handle,
// not a path that could have been replaced since openFile checked it.
func linked(f *os.File, _ os.FileInfo) bool {
	var info syscall.ByHandleFileInformation
	err := syscall.GetFileInformationByHandle(syscall.Handle(f.Fd()), &info)
	runtime.KeepAlive(f)
	return err != nil || info.NumberOfLinks != 1
}
