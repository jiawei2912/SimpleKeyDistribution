package commands

import (
	"errors"
	"os"
	"reflect"
	"testing"

	"github.com/jiawei2912/SimpleKeyDistribution/constants"
)

// install-service must write the unit file and then enable and start
// the service, so SKD is running without manual systemctl steps.
// A fresh install must write the unit file, make the manager re-read
// it, enable the service and start it — in that order.
func TestInstallServiceCreatesEnablesAndStartsService(t *testing.T) {
	installServiceTemplate()
	configDir := testConfigDir(t)
	fake := &systemctlFake{active: "inactive"}
	fake.install(t)

	if err := (InstallServiceCmd{}).Execute(nil); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Lstat(testUnitPath(configDir)); err != nil {
		t.Fatalf("install-service must write the unit file first: %v", err)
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

	if err := (InstallServiceCmd{}).Execute(nil); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Lstat(testUnitPath(configDir)); err != nil {
		t.Fatalf("install-service must write the unit file first: %v", err)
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

	if err := (InstallServiceCmd{}).Execute(nil); err == nil {
		t.Fatal("install-service must fail when reloading systemd fails")
	}

	if call := fake.call("enable"); call != nil {
		t.Fatalf("install-service must not enable the service after a failed daemon-reload, but called systemctl with %v", call)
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

	if err := (InstallServiceCmd{}).Execute(nil); err == nil {
		t.Fatal("install-service must fail when enabling the service fails")
	}

	// The unit file stays in place — only the enable failed; the user
	// can retry.
	if _, err := os.Lstat(testUnitPath(configDir)); err != nil {
		t.Fatalf("unit file must stay in place when enabling fails: %v", err)
	}
	for _, subcommand := range []string{"start", "restart"} {
		if call := fake.call(subcommand); call != nil {
			t.Fatalf("install-service must not %s the service after a failed enable, but called systemctl with %v", subcommand, call)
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

	if err := (InstallServiceCmd{}).Execute(nil); err == nil {
		t.Fatal("install-service must fail when starting the service fails")
	}

	if fake.call("enable") == nil {
		t.Fatal("install-service must enable the service before starting it")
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

	if err := (InstallServiceCmd{}).Execute(nil); err == nil {
		t.Fatal("install-service must fail when restarting the service fails")
	}

	if call := fake.call("start"); call != nil {
		t.Fatalf("install-service must restart — not start — a service that is already running, but called systemctl with %v", call)
	}
	if _, err := os.Lstat(testUnitPath(configDir)); err != nil {
		t.Fatalf("unit file must stay in place when restarting fails: %v", err)
	}
}
