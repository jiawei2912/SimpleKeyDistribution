package commands

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jiawei2912/SimpleKeyDistribution/constants"
	"github.com/jiawei2912/SimpleKeyDistribution/utils"
)

func TestCreateServiceWritesUnitFile(t *testing.T) {
	installServiceTemplate()
	configDir := testConfigDir(t)

	if err := (CreateServiceCmd{}).Execute(nil); err != nil {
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

	// The service must run this binary with its working directory pinned
	// to the binary's directory; SKD reads conf.yaml from there. The test
	// binary runs from a build directory away from the test's cwd, so
	// this assertion fails if createService ever reverts to os.Getwd().
	execPath, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"Description=" + constants.SystemServiceDescription,
		"ExecStart=" + execPath,
		"WorkingDirectory=" + utils.QuotePathIfNeeded(filepath.Dir(execPath)),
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

	if err := (CreateServiceCmd{}).Execute(nil); err != nil {
		t.Fatal(err)
	}
	if err := (CreateServiceCmd{}).Execute(nil); err != nil {
		t.Fatalf("second create-service: %v", err)
	}

	data, err := os.ReadFile(testUnitPath(configDir))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(string(data), "ExecStart="); got != 1 {
		t.Fatalf("unit file holds %d ExecStart lines, want 1:\n%s", got, data)
	}
}

// commands/assets/template.service is a copy of the real unit file
// template at the repository root (assets/template.service), embedded
// for the test build because a test binary cannot reach main's embed.
// This test fails the moment the two copies drift apart.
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
		t.Fatalf("commands/assets/template.service must stay identical to assets/template.service:\nrepo:\n%s\nembedded:\n%s",
			repoTemplate, embeddedTemplate)
	}
}
