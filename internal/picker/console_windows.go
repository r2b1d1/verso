package picker

import (
	"syscall"
	"unsafe"
)

var getConsoleProcessList = syscall.NewLazyDLL("kernel32.dll").NewProc("GetConsoleProcessList")

// OwnsConsole reports whether Windows opened a console just for this program,
// as it does for a double click, a shortcut or a folder dropped on the exe.
func OwnsConsole() bool {
	var ids [2]uint32
	// The result is the number of processes attached to the console.
	count, _, _ := getConsoleProcessList.Call(uintptr(unsafe.Pointer(&ids[0])), uintptr(len(ids)))
	return count == 1
}
