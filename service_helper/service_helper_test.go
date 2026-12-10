package service_helper

import (
	"embed"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/jiawei2912/SimpleKeyDistribution/config"
	"github.com/jiawei2912/SimpleKeyDistribution/constants"
	"github.com/jiawei2912/SimpleKeyDistribution/utils"
)

// The unit file lives in the user's systemd configuration directory;
// the tests point XDG_CONFIG_HOME at a scratch directory so they
// never touch the real one. getUnitFilePath reads the directory from
// the environment for exactly this reason.
//
// The stop/disable logic talks to the user's systemd manager; the
// tests swap utils.RunSystemctl for a fake (see systemctlFake) so they
// never stop or disable the real SKD service either.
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
// guarded, so only the first call has an effect.
func installServiceTemplate() {
	installServiceTemplateOnce.Do(func() {
		config.GetManager().ConfigureManager(config.ManagerConfig{Assets: testServiceTemplate})
	})
}

func TestCreateServiceWritesUnitFile(t *testing.T) {
	installServiceTemplate()
	configDir := testConfigDir(t)

	if err := CreateService(); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(testUnitPath(configDir))
	if err != nil {
		t.Fatal(err)
	}
	unit := string(data)

	// The embedded template must be fully filled in: no
	// placeholder may survive into the unit file.
	if strings.Contains(unit, "{{") {
		t.Fatalf("unit file holds an unfilled template placeholder:\n%s", unit)
	}

	// The service must start this binary from the directory it was
	// created in; SKD reads conf.yaml from its working directory.
	execPath, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	workingDir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"Description=" + constants.SystemServiceDescription,
		"ExecStart=" + execPath,
		"WorkingDirectory=" + workingDir,
		"Restart=on-failure",
		"WantedBy=default.target",
	} {
		if !strings.Contains(unit, want) {
			t.Fatalf("unit file is missing %q:\n%s", want, unit)
		}
	}

	// The unit file is world readable, like any installed unit.
	info, err := os.Stat(testUnitPath(configDir))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o644 {
		t.Errorf("unit file permissions = %o, want 644", info.Mode().Perm())
	}
}

// Creating the service again must overwrite the unit file, so the
// service tracks a moved or rebuilt binary instead of going stale.
func TestCreateServiceOverwritesExistingUnitFile(t *testing.T) {
	installServiceTemplate()
	configDir := testConfigDir(t)

	if err := CreateService(); err != nil {
		t.Fatal(err)
	}
	if err := CreateService(); err != nil {
		t.Fatalf("second CreateService: %v", err)
	}

	data, err := os.ReadFile(testUnitPath(configDir))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(string(data), "ExecStart="); got != 1 {
		t.Fatalf("unit file holds %d ExecStart lines, want 1:\n%s", got, data)
	}
}

// service_helper/assets/template.service is a copy of the real unit
// file template at the repository root (assets/template.service),
// embedded for the test build because a test binary cannot reach
// main's embed. This test fails the moment the two copies drift
// apart.
func TestServiceTemplateCopyMatchesRepoTemplate(t *testing.T) {
	repoTemplate, err := os.ReadFile("../assets/template.service")
	if err != nil {
		t.Fatal(err)
	}
	embeddedTemplate, err := testServiceTemplate.ReadFile(constants.SystemServiceTemplatePath)
	if err != nil {
		t.Fatal(err)
	}
	if string(repoTemplate) != string(embeddedTemplate) {
		t.Fatalf("service_helper/assets/template.service must stay identical to assets/template.service:\nrepo:\n%s\nembedded:\n%s",
			repoTemplate, embeddedTemplate)
	}
}

// InstallService must write the unit file and then enable and start
// the service, so SKD is running without manual systemctl steps.
// A fresh install must write the unit file, make the manager re-read
// it, enable the service and start it — in that order.
func TestInstallServiceCreatesEnablesAndStartsService(t *testing.T) {
	installServiceTemplate()
	configDir := testConfigDir(t)
	fake := &systemctlFake{active: "inactive"}
	fake.install(t)

	if err := InstallService(); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Lstat(testUnitPath(configDir)); err != nil {
		t.Fatalf("InstallService must write the unit file first: %v", err)
	}

	want := [][]string{
		{"--user", "daemon-reload"},
		{"--user", "enable", constants.SystemServiceName},
		{"--user", "is-active", constants.SystemServiceName},
		{"--user", "start", constants.SystemServiceName},
	}
	if !reflect.DeepEqual(fake.calls, want) {
		t.Fatalf("systemctl calls = %v, want %v", fake.calls, want)
	}
}

// Installing again while the service is already running must restart
// it, so the newly written unit file takes effect instead of leaving
// the old instance running.
func TestInstallServiceRestartsRunningService(t *testing.T) {
	installServiceTemplate()
	configDir := testConfigDir(t)
	fake := &systemctlFake{active: "active"}
	fake.install(t)

	if err := InstallService(); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Lstat(testUnitPath(configDir)); err != nil {
		t.Fatalf("InstallService must write the unit file first: %v", err)
	}

	want := [][]string{
		{"--user", "daemon-reload"},
		{"--user", "enable", constants.SystemServiceName},
		{"--user", "is-active", constants.SystemServiceName},
		{"--user", "restart", constants.SystemServiceName},
	}
	if !reflect.DeepEqual(fake.calls, want) {
		t.Fatalf("systemctl calls = %v, want %v", fake.calls, want)
	}
}

// A failed daemon-reload must surface before anything is asked of the
// manager: enable and start would race the manager's cached view of
// the unit otherwise.
func TestInstallServiceFailsWhenDaemonReloadFails(t *testing.T) {
	installServiceTemplate()
	configDir := testConfigDir(t)
	fake := &systemctlFake{daemonReloadErr: errors.New("systemd did not cooperate")}
	fake.install(t)

	if err := InstallService(); err == nil {
		t.Fatal("InstallService must fail when reloading systemd fails")
	}

	if call := fake.call("enable"); call != nil {
		t.Fatalf("InstallService must not enable the service after a failed daemon-reload, but called systemctl with %v", call)
	}
	if _, err := os.Lstat(testUnitPath(configDir)); err != nil {
		t.Fatalf("unit file must stay in place when the daemon-reload fails: %v", err)
	}
}

// A failed enable must surface, and nothing may be started.
func TestInstallServiceFailsWhenEnableFails(t *testing.T) {
	installServiceTemplate()
	configDir := testConfigDir(t)
	fake := &systemctlFake{enableErr: errors.New("systemd did not cooperate")}
	fake.install(t)

	if err := InstallService(); err == nil {
		t.Fatal("InstallService must fail when enabling the service fails")
	}

	// The unit file stays in place — only the enable failed; the user
	// can retry.
	if _, err := os.Lstat(testUnitPath(configDir)); err != nil {
		t.Fatalf("unit file must stay in place when enabling fails: %v", err)
	}
	for _, subcommand := range []string{"start", "restart"} {
		if call := fake.call(subcommand); call != nil {
			t.Fatalf("InstallService must not %s the service after a failed enable, but called systemctl with %v", subcommand, call)
		}
	}
}

// A failed start must surface too. The service stays enabled and will
// start on the next login; the user can retry or start it manually.
func TestInstallServiceFailsWhenStartFails(t *testing.T) {
	installServiceTemplate()
	configDir := testConfigDir(t)
	fake := &systemctlFake{active: "inactive", startErr: errors.New("systemd did not cooperate")}
	fake.install(t)

	if err := InstallService(); err == nil {
		t.Fatal("InstallService must fail when starting the service fails")
	}

	if fake.call("enable") == nil {
		t.Fatal("InstallService must enable the service before starting it")
	}
	if _, err := os.Lstat(testUnitPath(configDir)); err != nil {
		t.Fatalf("unit file must stay in place when starting fails: %v", err)
	}
}

// A failed restart of a running service must surface; a retry will
// restart it.
func TestInstallServiceFailsWhenRestartFails(t *testing.T) {
	installServiceTemplate()
	configDir := testConfigDir(t)
	fake := &systemctlFake{active: "active", restartErr: errors.New("systemd did not cooperate")}
	fake.install(t)

	if err := InstallService(); err == nil {
		t.Fatal("InstallService must fail when restarting the service fails")
	}

	if call := fake.call("start"); call != nil {
		t.Fatalf("InstallService must restart — not start — a service that is already running, but called systemctl with %v", call)
	}
	if _, err := os.Lstat(testUnitPath(configDir)); err != nil {
		t.Fatalf("unit file must stay in place when restarting fails: %v", err)
	}
}

// systemctlFake answers the systemctl calls RemoveService and
// InstallService make with canned statuses and records each
// invocation, so tests can assert on them and never reach the user's
// real systemd instance.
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

// writeTestUnitFile plants a unit file for RemoveService to remove.
// RemoveService only cares that the file is there, not how it was
// written, so the removal tests do not go through CreateService.
func writeTestUnitFile(t *testing.T, configDir string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(testUnitPath(configDir)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(testUnitPath(configDir), []byte("[Unit]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRemoveServiceRemovesUnitFile(t *testing.T) {
	configDir := testConfigDir(t)
	fake := &systemctlFake{active: "inactive", enabled: "disabled"}
	fake.install(t)
	writeTestUnitFile(t, configDir)

	if err := RemoveService(); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Lstat(testUnitPath(configDir)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unit file still exists at %s", testUnitPath(configDir))
	}

	// The service was neither running nor enabled, so systemd must not
	// have been asked to stop or disable anything.
	for _, subcommand := range []string{"stop", "disable"} {
		if call := fake.call(subcommand); call != nil {
			t.Fatalf("RemoveService must not %s a service that is not running or enabled, but called systemctl with %v", subcommand, call)
		}
	}
}

// A running service has to be stopped and disabled before the unit
// file goes away, or systemd keeps the unit loaded and running.
func TestRemoveServiceStopsAndDisablesRunningService(t *testing.T) {
	configDir := testConfigDir(t)
	fake := &systemctlFake{active: "active", enabled: "enabled"}
	fake.install(t)
	writeTestUnitFile(t, configDir)

	if err := RemoveService(); err != nil {
		t.Fatal(err)
	}

	for subcommand, want := range map[string][]string{
		"stop":    {"--user", "stop", constants.SystemServiceName},
		"disable": {"--user", "disable", constants.SystemServiceName},
	} {
		call := fake.call(subcommand)
		if call == nil {
			t.Fatalf("RemoveService must %s a running service before removing the unit file", subcommand)
		}
		if !reflect.DeepEqual(call, want) {
			t.Fatalf("systemctl %s called with %v, want %v", subcommand, call, want)
		}
	}

	if _, err := os.Lstat(testUnitPath(configDir)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unit file still exists at %s", testUnitPath(configDir))
	}
}

// An enabled service that is not running still has to be disabled:
// removing the unit file alone would leave a dangling enablement
// symlink behind.
func TestRemoveServiceDisablesEnabledButStoppedService(t *testing.T) {
	configDir := testConfigDir(t)
	fake := &systemctlFake{active: "failed", enabled: "enabled"}
	fake.install(t)
	writeTestUnitFile(t, configDir)

	if err := RemoveService(); err != nil {
		t.Fatal(err)
	}

	if fake.call("disable") == nil {
		t.Fatal("RemoveService must disable an enabled service even when it is not running")
	}
	if call := fake.call("stop"); call != nil {
		t.Fatalf("RemoveService must not stop a service that is not running, but called systemctl with %v", call)
	}

	if _, err := os.Lstat(testUnitPath(configDir)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unit file still exists at %s", testUnitPath(configDir))
	}
}

// If the service cannot be stopped, the unit file must stay: removing
// it would leave a loaded unit running in systemd with no file behind
// it. Disable is never reached.
func TestRemoveServiceKeepsUnitFileWhenStopFails(t *testing.T) {
	configDir := testConfigDir(t)
	fake := &systemctlFake{
		active:  "active",
		enabled: "enabled",
		stopErr: errors.New("systemd did not cooperate"),
	}
	fake.install(t)
	writeTestUnitFile(t, configDir)

	err := RemoveService()
	if err == nil {
		t.Fatal("RemoveService must fail when stopping a running service fails")
	}

	if _, statErr := os.Lstat(testUnitPath(configDir)); statErr != nil {
		t.Fatalf("unit file must stay in place when stopping fails: %v", statErr)
	}
	if call := fake.call("disable"); call != nil {
		t.Fatalf("RemoveService must not disable after a failed stop, but called systemctl with %v", call)
	}
}

// Same for disabling: a stopped but still enabled service would be
// restarted on the next login, so the unit file has to stay.
func TestRemoveServiceKeepsUnitFileWhenDisableFails(t *testing.T) {
	configDir := testConfigDir(t)
	fake := &systemctlFake{
		active:     "active",
		enabled:    "enabled",
		disableErr: errors.New("systemd did not cooperate"),
	}
	fake.install(t)
	writeTestUnitFile(t, configDir)

	err := RemoveService()
	if err == nil {
		t.Fatal("RemoveService must fail when disabling an enabled service fails")
	}

	if _, statErr := os.Lstat(testUnitPath(configDir)); statErr != nil {
		t.Fatalf("unit file must stay in place when disabling fails: %v", statErr)
	}
}

// Removing with no unit file in place is a no-op, not an error: the
// end state the user asked for (no service file) already holds.
func TestRemoveServiceWithoutUnitFile(t *testing.T) {
	configDir := testConfigDir(t)
	fake := &systemctlFake{active: "active", enabled: "enabled"}
	fake.install(t)

	if err := RemoveService(); err != nil {
		t.Fatalf("RemoveService with no unit file must be a no-op, got %v", err)
	}

	if _, err := os.Lstat(testUnitPath(configDir)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("no unit file may be created by removing one")
	}

	if len(fake.calls) != 0 {
		t.Fatalf("RemoveService with no unit file must not talk to systemd, but called systemctl with %v", fake.calls)
	}
}
