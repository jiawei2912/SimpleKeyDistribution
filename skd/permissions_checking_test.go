package skd

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/jiawei2912/SimpleKeyDistribution/config"
	"github.com/jiawei2912/SimpleKeyDistribution/constants"
)

func TestCheckAndFixAuthorisedKeysPermissions(t *testing.T) {
	dir := t.TempDir()
	keysPath := config.PathString(filepath.Join(dir, "authorized_keys"))

	// A missing file is fine: there is nothing to check yet.
	ok, err := CheckAuthorisedKeysPermissions(keysPath)
	if err != nil || !ok {
		t.Fatalf("got (%v, %v), want (true, nil) for a missing file", ok, err)
	}

	// A file with the wrong permissions must be reported...
	if err := os.WriteFile(keysPath.String(), []byte(userKey+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ok, err = CheckAuthorisedKeysPermissions(keysPath)
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Fatal("got ok=true for a world-readable file, want false")
	}

	// ...and fixed.
	if err := FixAuthorisedKeysPermissions(keysPath); err != nil {
		t.Fatal(err)
	}
	ok, err = CheckAuthorisedKeysPermissions(keysPath)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatalf("got ok=false after fixing, want true")
	}

	info, err := os.Stat(keysPath.String())
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != constants.ExpectedAuthorisedKeysPermissions {
		t.Errorf("permissions after fixing = %o, want %o", info.Mode().Perm(), constants.ExpectedAuthorisedKeysPermissions)
	}
}
