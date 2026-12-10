package commands

import (
	"embed"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/jiawei2912/SimpleKeyDistribution/config"
	"github.com/jiawei2912/SimpleKeyDistribution/constants"
	"github.com/jiawei2912/SimpleKeyDistribution/utils"
)

// The unit file lives in the user's systemd configuration directory;
// the tests point XDG_CONFIG_HOME at a scratch directory so they
// never touch the real one. GetUserServiceFileDir reads the directory
// from the environment for exactly this reason.
//
// The service commands talk to the user's systemd manager; the tests
// swap utils.RunSystemctl for a fake (see systemctlFake) so they never
// stop, disable or start the real SKD service either.
func testConfigDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	return dir
}

func testUnitPath(configDir string) string {
	return filepath.Join(configDir, "systemd", "user", constants.SystemServiceName+".service")
}

// The unit file template lives in the repository's assets directory,
// which only main embeds and hands to the config manager — a test
// binary cannot reach main's embed. The test build embeds its own copy
// (assets/template.service in this package, under the same path the
// manager looks it up by) and installs it into the manager below.
// TestServiceTemplateCopyMatchesRepoTemplate fails if the two copies
// ever drift apart.
//
//go:embed assets/template.service
var testServiceTemplate embed.FS

var installServiceTemplateOnce sync.Once

// installServiceTemplate hands the test build's embedded copy of the
// unit file template to the config manager. ConfigureManager is once
// guarded, so only the first call has an effect — every test that
// needs the template shares this one configuration.
func installServiceTemplate() {
	installServiceTemplateOnce.Do(func() {
		config.GetManager().ConfigureManager(config.ManagerConfig{Assets: testServiceTemplate})
	})
}

// systemctlFake answers the systemctl calls the service commands make
// with canned statuses and records each invocation, so tests can assert
// on them and never reach the user's real systemd instance.
type systemctlFake struct {
	active          string // canned answer to is-active
	enabled         string // canned answer to is-enabled
	stopErr         error  // failure to report for stop
	disableErr      error  // failure to report for disable
	enableErr       error  // failure to report for enable
	startErr        error  // failure to report for start
	restartErr      error  // failure to report for restart
	daemonReloadErr error  // failure to report for daemon-reload

	calls [][]string
}

// install replaces the package's systemctl runner with the fake for
// the duration of the test.
func (f *systemctlFake) install(t *testing.T) {
	t.Helper()
	original := utils.RunSystemctl
	utils.RunSystemctl = func(args ...string) ([]byte, error) {
		f.calls = append(f.calls, args)
		switch args[1] { // calls are always "--user", subcommand, ...
		case "is-active":
			return []byte(f.active + "\n"), nil
		case "is-enabled":
			return []byte(f.enabled + "\n"), nil
		case "stop":
			return nil, f.stopErr
		case "disable":
			return nil, f.disableErr
		case "enable":
			return nil, f.enableErr
		case "start":
			return nil, f.startErr
		case "restart":
			return nil, f.restartErr
		case "daemon-reload":
			return nil, f.daemonReloadErr
		}
		return nil, nil
	}
	t.Cleanup(func() { utils.RunSystemctl = original })
}

// call returns the arguments of the call made with the given
// subcommand, or nil when none was made.
func (f *systemctlFake) call(subcommand string) []string {
	for _, args := range f.calls {
		if len(args) >= 2 && args[1] == subcommand {
			return args
		}
	}
	return nil
}

// writeTestUnitFile plants a unit file for remove-service to remove.
// remove-service only cares that the file is there, not how it was
// written, so the removal tests do not go through create-service.
func writeTestUnitFile(t *testing.T, configDir string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(testUnitPath(configDir)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(testUnitPath(configDir), []byte("[Unit]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}
