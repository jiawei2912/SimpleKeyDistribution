package skd

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/jiawei2912/SimpleKeyDistribution/config"
	"github.com/jiawei2912/SimpleKeyDistribution/constants"
)

func TestReadAuthorisedKeysClassifiesByKeyMaterial(t *testing.T) {
	dir := setup(t)
	keysPath := filepath.Join(dir, "authorized_keys")

	// Mixed file: SKD-managed lines (as a previous run wrote them) and
	// a key SKD does not manage.
	writeFileLines(t, keysPath, []string{
		keyOneMarked,
		userKey,
		keyTwoMarked,
	})

	skdKeys, otherKeys, err := readAuthorisedKeys(keysPath, []string{keyOne, keyTwo})
	if err != nil {
		t.Fatal(err)
	}

	// Lines are returned as they appear in the file, in file order.
	if want := []string{keyOneMarked, keyTwoMarked}; !slices.Equal(skdKeys, want) {
		t.Fatalf("skd keys = %q, want %q", skdKeys, want)
	}
	if want := []string{userKey}; !slices.Equal(otherKeys, want) {
		t.Fatalf("other keys = %q, want %q", otherKeys, want)
	}
}

// The classification must never rely on the comment: a managed key is
// recognised whatever the comment, options, or formatting of either
// line says.
func TestReadAuthorisedKeysIgnoresCommentsAndFormatting(t *testing.T) {
	dir := setup(t)
	keysPath := filepath.Join(dir, "authorized_keys")

	renamedComment := "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIKjGqcr1FcF6wuLs10IJ5L8xhfgMhMzRkK1LRx1Rjqie totally-renamed-comment"
	writeFileLines(t, keysPath, []string{
		renamedComment,                // same key, comment replaced, no prefix
		"restrict " + keyTwoNoComment, // same key, leading options
		userKey,
	})

	skdKeys, otherKeys, err := readAuthorisedKeys(keysPath, []string{keyTwo})
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{renamedComment, "restrict " + keyTwoNoComment}; !slices.Equal(skdKeys, want) {
		t.Fatalf("skd keys = %q, want both lines of the managed key", skdKeys)
	}
	if want := []string{userKey}; !slices.Equal(otherKeys, want) {
		t.Fatalf("other keys = %q, want %q", otherKeys, want)
	}
}

// A key the key server dropped is still SKD's: previousSKDKeys covers
// both the keys still fetched and the dropped ones, so the stale copy
// in the file is recognised and left out of the update.
func TestReadAuthorisedKeysMatchesRemovedKeys(t *testing.T) {
	dir := setup(t)
	keysPath := filepath.Join(dir, "authorized_keys")

	writeFileLines(t, keysPath, []string{
		keyOneMarked, // dropped by the key server
		userKey,
		keyTwo, // still managed, present without the prefix
	})

	// The previous managed set: keyOne has since been dropped, keyTwo
	// is still fetched; the reader gets them as one list.
	skdKeys, otherKeys, err := readAuthorisedKeys(keysPath, []string{keyOne, keyTwo})
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{keyOneMarked, keyTwo}; !slices.Equal(skdKeys, want) {
		t.Fatalf("skd keys = %q, want the dropped and the still-managed copies %q", skdKeys, want)
	}
	if want := []string{userKey}; !slices.Equal(otherKeys, want) {
		t.Fatalf("other keys = %q, want %q", otherKeys, want)
	}
}

// A line carrying the SKD prefix is NOT managed by virtue of the
// prefix alone: without a matching key in previousSKDKeys it is
// treated as anyone else's key.
func TestReadAuthorisedKeysPrefixAloneIsNotManaged(t *testing.T) {
	dir := setup(t)
	keysPath := filepath.Join(dir, "authorized_keys")

	writeFileLines(t, keysPath, []string{userKeyMarked})

	skdKeys, otherKeys, err := readAuthorisedKeys(keysPath, []string{keyOne})
	if err != nil {
		t.Fatal(err)
	}
	if len(skdKeys) != 0 {
		t.Fatalf("skd keys = %q, want none: the comment must not identify keys", skdKeys)
	}
	if want := []string{userKeyMarked}; !slices.Equal(otherKeys, want) {
		t.Fatalf("other keys = %q, want %q", otherKeys, want)
	}
}

func TestReadAuthorisedKeysUnparseableLineIsOther(t *testing.T) {
	dir := setup(t)
	keysPath := filepath.Join(dir, "authorized_keys")

	// A line SKD could not have written, since SKD only writes keys
	// that parse. It is warned about and classified as anyone else's.
	writeFileLines(t, keysPath, []string{invalidKey, keyOneMarked})

	skdKeys, otherKeys, err := readAuthorisedKeys(keysPath, []string{keyOne})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{keyOneMarked}; !slices.Equal(skdKeys, want) {
		t.Fatalf("skd keys = %q, want %q", skdKeys, want)
	}
	if want := []string{invalidKey}; !slices.Equal(otherKeys, want) {
		t.Fatalf("other keys = %q, want %q", otherKeys, want)
	}
}

// An entry in the previous keys that cannot be parsed (e.g. the key
// log got corrupted) is warned about and matches nothing: it must not
// break the classification of the parseable keys.
func TestReadAuthorisedKeysToleratesUnparseablePreviousKeys(t *testing.T) {
	dir := setup(t)
	keysPath := filepath.Join(dir, "authorized_keys")

	writeFileLines(t, keysPath, []string{
		keyOneMarked,
		userKey,
	})

	skdKeys, otherKeys, err := readAuthorisedKeys(keysPath, []string{invalidKey, keyOne})
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{keyOneMarked}; !slices.Equal(skdKeys, want) {
		t.Fatalf("skd keys = %q, want %q", skdKeys, want)
	}
	if want := []string{userKey}; !slices.Equal(otherKeys, want) {
		t.Fatalf("other keys = %q, want %q", otherKeys, want)
	}
}

func TestReadAuthorisedKeysMissingFile(t *testing.T) {
	dir := setup(t)

	// A missing file is not an error: there is nothing to keep or
	// delete yet.
	skdKeys, otherKeys, err := readAuthorisedKeys(filepath.Join(dir, "authorized_keys"), []string{keyOne})
	if err != nil {
		t.Fatal(err)
	}
	if len(skdKeys) != 0 || len(otherKeys) != 0 {
		t.Fatalf("got (%q, %q), want no keys for a missing file", skdKeys, otherKeys)
	}
}

func TestReadAuthorisedKeysEmptyFile(t *testing.T) {
	dir := setup(t)
	keysPath := filepath.Join(dir, "authorized_keys")
	if err := os.WriteFile(keysPath, []byte("\n  \n"), 0o600); err != nil {
		t.Fatal(err)
	}

	skdKeys, otherKeys, err := readAuthorisedKeys(keysPath, []string{keyOne, keyTwo})
	if err != nil {
		t.Fatal(err)
	}
	if len(skdKeys) != 0 || len(otherKeys) != 0 {
		t.Fatalf("got (%q, %q), want no keys from an empty file", skdKeys, otherKeys)
	}
}

// The key log is the reference for the check: missingKeys holds the
// key log keys that are not in the file, extraKeys holds the lines
// in the file that are not in the key log, both compared by key
// material, never by comment. Which of them count as deviations is
// the caller's decision (append mode only rejects missingKeys,
// override mode rejects both); these tests pin what the check
// reports, not how it is interpreted.
func TestCheckAuthorisedKeysAsExpected(t *testing.T) {
	tests := []struct {
		name        string
		keyLog      []string // nil: no key log at all
		file        []string // nil: no authorised keys file at all
		wantMissing []string
		wantExtra   []string
	}{
		{
			name:        "file holds exactly the key log keys",
			keyLog:      []string{keyOne, keyTwo},
			file:        []string{keyOneMarked, keyTwoMarked},
			wantMissing: nil,
			wantExtra:   nil,
		},
		{
			// Unmanaged keys and unparseable lines are extra, never
			// missing.
			name:        "unmanaged keys and unparseable lines are extra",
			keyLog:      []string{keyOne},
			file:        []string{userKey, invalidKey, keyOneMarked},
			wantMissing: nil,
			wantExtra:   []string{userKey, invalidKey},
		},
		{
			// The comment (and with it the SKD prefix) is not part
			// of the comparison, only the key material is.
			name:        "a managed key without the prefix is not missing",
			keyLog:      []string{keyOne},
			file:        []string{keyOne},
			wantMissing: nil,
			wantExtra:   nil,
		},
		{
			// Missing keys are reported in key log order.
			name:        "key log keys are missing from the file",
			keyLog:      []string{keyOne, keyTwo},
			file:        []string{keyOneMarked},
			wantMissing: []string{keyTwo},
			wantExtra:   nil,
		},
		{
			// A missing file counts as an empty one, so every key
			// log key is missing from it.
			name:        "a missing file counts as empty",
			keyLog:      []string{keyOne, keyTwo},
			file:        nil,
			wantMissing: []string{keyOne, keyTwo},
			wantExtra:   nil,
		},
		{
			name:        "duplicate key log entries with the key present",
			keyLog:      []string{keyOne, keyOne},
			file:        []string{keyOneMarked},
			wantMissing: nil,
			wantExtra:   nil,
		},
		{
			// A corrupted key log must not fail the check: the
			// parseable keys are still compared.
			name:        "unparseable key log entries are ignored",
			keyLog:      []string{invalidKey, keyOne},
			file:        []string{keyOneMarked},
			wantMissing: nil,
			wantExtra:   nil,
		},
		{
			// With no key log every line in the file is extra.
			name:        "an empty key log marks every line extra",
			keyLog:      nil,
			file:        []string{userKey, invalidKey},
			wantMissing: nil,
			wantExtra:   []string{userKey, invalidKey},
		},
		{
			// The SKD prefix must not make a line managed: only the
			// key log says what SKD manages.
			name:        "a marked line not in the key log is extra",
			keyLog:      []string{keyOne},
			file:        []string{keyOneMarked, userKeyMarked},
			wantMissing: nil,
			wantExtra:   []string{userKeyMarked},
		},
		{
			// First run: nothing managed, no file yet.
			name:        "an empty key log and no file",
			keyLog:      nil,
			file:        nil,
			wantMissing: nil,
			wantExtra:   nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := setup(t)
			keysPath := config.PathString(filepath.Join(dir, "authorized_keys"))

			if tt.keyLog != nil {
				writeFileLines(t, constants.KeyLogPath, tt.keyLog)
			}
			if tt.file != nil {
				writeFileLines(t, keysPath.String(), tt.file)
			}

			gotMissing, gotExtra, err := CheckAuthorisedKeysAsExpected(keysPath)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(gotMissing, tt.wantMissing) {
				t.Fatalf("missing keys = %q, want %q", gotMissing, tt.wantMissing)
			}
			if !slices.Equal(gotExtra, tt.wantExtra) {
				t.Fatalf("extra keys = %q, want %q", gotExtra, tt.wantExtra)
			}
		})
	}
}

// A file that cannot be read is an error, not a verdict: the caller
// must not mistake a broken read for a healthy or a drifted file.
func TestCheckAuthorisedKeysAsExpectedUnreadableFile(t *testing.T) {
	dir := setup(t)
	keysPath := config.PathString(filepath.Join(dir, "authorized_keys"))

	// A directory cannot be read as a file.
	if err := os.Mkdir(keysPath.String(), 0o755); err != nil {
		t.Fatal(err)
	}

	if _, _, err := CheckAuthorisedKeysAsExpected(keysPath); err == nil {
		t.Fatal("want an error for an authorised keys file that cannot be read")
	}
}
