//go:build !windows

package main

import "os"

// restrictTokenFile deja el token legible solo por el usuario actual.
func restrictTokenFile(path string) error {
	return os.Chmod(path, 0o600)
}
