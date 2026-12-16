package update

import (
	"errors"
	"os"
	"os/exec"
)

// Windows cannot replace a running process, so the old one waits for the new.
func replaceProcess(executable string, args, env []string) (int, error) {
	cmd := exec.Command(executable, args[1:]...)
	cmd.Env, cmd.Stdin, cmd.Stdout, cmd.Stderr = env, os.Stdin, os.Stdout, os.Stderr
	err := cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode(), nil
	}
	return 0, err
}
