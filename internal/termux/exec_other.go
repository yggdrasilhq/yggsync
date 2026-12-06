//go:build !unix

package termux

import "os/exec"

func configureProcessGroup(_ *exec.Cmd) {}
