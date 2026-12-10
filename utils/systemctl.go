package utils

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/jiawei2912/SimpleKeyDistribution/constants"
)

func GetUserServiceFilePath() (string, error) {
	if configDir := os.Getenv("XDG_CONFIG_HOME"); configDir != "" {
		return filepath.Join(configDir, "systemd", "user"), nil
	}

	if homeDir, err := GetUserHomeDir(); err == nil {
		return filepath.Join(homeDir, constants.SystemServiceRelDirectory), nil
	}

	return "", errors.New("could not determine the current user's service file directory")
}

// RunSystemctl wraps exec systemctl. Convenient place to mock for testing.
var RunSystemctl = func(args ...string) ([]byte, error) {
	return exec.Command("systemctl", args...).Output()
}

func IsSystemctlServiceActive(serviceName string) bool {
	out, _ := RunSystemctl("--user", "is-active", serviceName)
	return strings.TrimSpace(string(out)) == "active"
}

func SystemctlStart(serviceName string) error {
	_, err := RunSystemctl("--user", "start", serviceName)
	return insertSystemctlStdErr(err)
}

func SystemctlStop(serviceName string) error {
	_, err := RunSystemctl("--user", "stop", serviceName)
	return insertSystemctlStdErr(err)
}

func IsSystemctlServiceEnabled(serviceName string) bool {
	out, _ := RunSystemctl("--user", "is-enabled", serviceName)
	state := strings.TrimSpace(string(out))
	return state == "enabled" || state == "enabled-runtime"
}

func SystemctlEnable(serviceName string) error {
	_, err := RunSystemctl("--user", "enable", serviceName)
	return insertSystemctlStdErr(err)
}

func SystemctlDisable(serviceName string) error {
	_, err := RunSystemctl("--user", "disable", serviceName)
	return insertSystemctlStdErr(err)
}

func SystemctlRestart(serviceName string) error {
	_, err := RunSystemctl("--user", "restart", serviceName)
	return insertSystemctlStdErr(err)
}

func SystemctlDaemonReload() error {
	_, err := RunSystemctl("--user", "daemon-reload")
	return insertSystemctlStdErr(err)
}

func insertSystemctlStdErr(err error) error {
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok && len(exitErr.Stderr) > 0 {
		return fmt.Errorf("%s", strings.TrimSpace(string(exitErr.Stderr)))
	}
	return err
}
