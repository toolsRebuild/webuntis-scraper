//go:build unix

package cli

import "syscall"

// setUmask uses the umask of the capture (022).
func setUmask() { syscall.Umask(0o022) }
