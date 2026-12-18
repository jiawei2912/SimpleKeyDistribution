package skd

import (
	"os"
	"slices"
	"testing"

	"github.com/jiawei2912/SimpleKeyDistribution/constants"
)

func TestKeyLogRoundTrip(t *testing.T) {
	setup(t)

	if err := writeKeyLog([]string{keyOne, keyTwo}); err != nil {
		t.Fatal(err)
	}
	if got := ReadKeyLog(); !slices.Equal(got, []string{keyOne, keyTwo}) {
		t.Fatalf("key log = %q, want [keyOne keyTwo]", got)
	}

	// An empty set clears the log.
	if err := writeKeyLog(nil); err != nil {
		t.Fatal(err)
	}
	if got := ReadKeyLog(); len(got) != 0 {
		t.Fatalf("key log = %q, want empty", got)
	}
}

func TestReadKeyLogMissing(t *testing.T) {
	setup(t)
	// No key log yet (e.g. first run): SKD manages nothing.
	if got := ReadKeyLog(); len(got) != 0 {
		t.Fatalf("key log = %q, want empty", got)
	}
}

func TestWriteKeyLogPermissions(t *testing.T) {
	setup(t)

	if err := writeKeyLog([]string{keyOne}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(constants.KeyLogPath)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != constants.ExpectedAuthorisedKeysPermissions {
		t.Errorf("key log permissions = %o, want %o", info.Mode().Perm(), constants.ExpectedAuthorisedKeysPermissions)
	}
}
