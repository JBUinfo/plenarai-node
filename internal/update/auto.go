package update

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/plenarai/cli/internal/config"
)

// restartedEnv stops a restart loop if an installed update does not take effect.
const restartedEnv = "PLENARAI_UPDATED_TO"

// secondSource is served by the PlenarAI website, whose deployment verifies the
// release signature. Automatic updates need both places to agree, so one
// compromised account cannot push a program to every node.
func secondSource() string {
	return strings.TrimRight(config.ServerURL, "/") + "/downloads/SHA256SUMS.txt"
}

// Auto installs the latest release without asking. It returns the new tag, or
// "" when there is nothing to install. Development builds are left alone.
func Auto() (string, error) {
	if config.Version == "dev" || strings.HasSuffix(config.Version, ".local") {
		return "", nil
	}
	rel, err := LatestRelease()
	if err != nil {
		return "", err
	}
	if !isNewer(rel.TagName, config.Version) || os.Getenv(restartedEnv) == rel.TagName {
		return "", nil
	}
	if err := install(rel, secondSource()); err != nil {
		return "", err
	}
	return rel.TagName, nil
}

// Executable returns the program's path. Call it before installing an update:
// afterwards the system may report the replaced file.
func Executable() (string, error) {
	path, err := os.Executable()
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		path = resolved
	}
	return path, nil
}

// Restart runs the installed program with the same arguments. It returns only
// on failure, or on Windows with the exit code of the new process.
func Restart(executable, tag string) (int, error) {
	env := append(os.Environ(), restartedEnv+"="+tag)
	code, err := replaceProcess(executable, os.Args, env)
	if err != nil {
		return 1, fmt.Errorf("the update was installed but could not start; run the same command again: %w", err)
	}
	return code, nil
}
