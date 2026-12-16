//go:build !windows

package update

import "syscall"

func replaceProcess(executable string, args, env []string) (int, error) {
	return 0, syscall.Exec(executable, args, env)
}
