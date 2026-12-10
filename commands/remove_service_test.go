package commands

import (
	"errors"
	"os"
	"reflect"
	"testing"

	"github.com/jiawei2912/SimpleKeyDistribution/constants"
)

func TestRemoveServiceRemovesUnitFile(t *testing.T) {
	configDir := testConfigDir(t)
	fake := &systemctlFake{active: "inactive", enabled: "disabled"}
	fake.install(t)
	writeTestUnitFile(t, configDir)

	if err := (RemoveServiceCmd{}).Execute(nil); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Lstat(testUnitPath(configDir)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unit file still exists at %s", testUnitPath(configDir))
	}

	// The service was neither running nor enabled, so systemd must not
	// have been asked to stop or disable anything.
	for _, subcommand := range []string{"stop", "disable"} {
		if call := fake.call(subcommand); call != nil {
			t.Fatalf("remove-service must not %s a service that is not running or enabled, but called systemctl with %v", subcommand, call)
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

	if err := (RemoveServiceCmd{}).Execute(nil); err != nil {
		t.Fatal(err)
	}

	for subcommand, want := range map[string][]string{
		"stop":    {"--user", "stop", constants.SystemServiceName},
		"disable": {"--user", "disable", constants.SystemServiceName},
	} {
		call := fake.call(subcommand)
		if call == nil {
			t.Fatalf("remove-service must %s a running service before removing the unit file", subcommand)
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

	if err := (RemoveServiceCmd{}).Execute(nil); err != nil {
		t.Fatal(err)
	}

	if fake.call("disable") == nil {
		t.Fatal("remove-service must disable an enabled service even when it is not running")
	}
	if call := fake.call("stop"); call != nil {
		t.Fatalf("remove-service must not stop a service that is not running, but called systemctl with %v", call)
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

	err := (RemoveServiceCmd{}).Execute(nil)
	if err == nil {
		t.Fatal("remove-service must fail when stopping a running service fails")
	}

	if _, statErr := os.Lstat(testUnitPath(configDir)); statErr != nil {
		t.Fatalf("unit file must stay in place when stopping fails: %v", statErr)
	}
	if call := fake.call("disable"); call != nil {
		t.Fatalf("remove-service must not disable after a failed stop, but called systemctl with %v", call)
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

	err := (RemoveServiceCmd{}).Execute(nil)
	if err == nil {
		t.Fatal("remove-service must fail when disabling an enabled service fails")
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

	if err := (RemoveServiceCmd{}).Execute(nil); err != nil {
		t.Fatalf("remove-service with no unit file must be a no-op, got %v", err)
	}

	if _, err := os.Lstat(testUnitPath(configDir)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("no unit file may be created by removing one")
	}

	if len(fake.calls) != 0 {
		t.Fatalf("remove-service with no unit file must not talk to systemd, but called systemctl with %v", fake.calls)
	}
}
