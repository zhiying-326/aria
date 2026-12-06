//go:build windows

package ffaudio

import "syscall"

// Windows has no dlopen; the loader lives in syscall, as MyGo's own
// native bindings use it there.
func loadLib(name string) (uintptr, error) {
	h, err := syscall.LoadLibrary(name)
	return uintptr(h), err
}

func libSym(h uintptr, name string) (uintptr, error) {
	return syscall.GetProcAddress(syscall.Handle(h), name)
}
