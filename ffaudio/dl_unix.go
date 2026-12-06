//go:build !windows

package ffaudio

import "github.com/ebitengine/purego"

func loadLib(name string) (uintptr, error) {
	return purego.Dlopen(name, purego.RTLD_NOW|purego.RTLD_GLOBAL)
}

func libSym(h uintptr, name string) (uintptr, error) {
	return purego.Dlsym(h, name)
}
