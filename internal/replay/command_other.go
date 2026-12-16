//go:build !sim && !unix

package replay

import "os/exec"

func configureCommand(cmd *exec.Cmd) {}
