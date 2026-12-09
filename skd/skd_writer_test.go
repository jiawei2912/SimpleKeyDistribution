package skd

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/jiawei2912/SimpleKeyDistribution/config"
	"github.com/jiawei2912/SimpleKeyDistribution/constants"
)

func TestInsertSKDCommentPrefix(t *testing.T) {
	tests := []struct {
		name    string
		key     string
		want    string
		wantErr bool
	}{
		{
			// The prefix is prepended to the existing comment.
			name: "key with comment",
			key:  keyOne,
			want: keyOneMarked,
		},
		{
			// A key without a comment gets only the prefix.
			name: "key without comment",
			key:  keyTwoNoComment,
			want: keyTwoNoComment + " " + constants.SKDKeyCommentPrefix,
		},
		{
			// Surrounding whitespace is not carried into the line.
			name: "padded key",
			key:  "  " + keyOne + "  ",
			want: keyOneMarked,
		},
		{
			// Leading options are preserved in front of the key.
			name: "key with options",
			key:  "restrict " + keyTwoNoComment,
			want: "restrict " + keyTwoNoComment + " " + constants.SKDKeyCommentPrefix,
		},
		{
			name:    "unparseable key",
			key:     invalidKey,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := insertSKDCommentPrefix(tt.key)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("insertSKDCommentPrefix(%q) = %q, want an error", tt.key, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("insertSKDCommentPrefix(%q): %v", tt.key, err)
			}
			if got != tt.want {
				t.Fatalf("insertSKDCommentPrefix(%q) = %q, want %q", tt.key, got, tt.want)
			}
		})
	}
}

// The lines insertSKDCommentPrefix writes must be recognised as
// managed when the file is read back, by key material alone.
func TestWrittenLinesAreRecognisedAsManaged(t *testing.T) {
	keys := []string{keyOne, keyTwo, userKey, keyTwoNoComment}

	var marked []string
	for _, key := range keys {
		line, err := insertSKDCommentPrefix(key)
		if err != nil {
			t.Fatalf("insertSKDCommentPrefix(%q): %v", key, err)
		}
		marked = append(marked, line)
	}

	dir := setup(t)
	writeFileLines(t, filepath.Join(dir, "authorized_keys"), marked)

	skdKeys, otherKeys, err := readAuthorisedKeys(filepath.Join(dir, "authorized_keys"), keys)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(skdKeys, marked) {
		t.Fatalf("skd keys = %q, want the written lines %q", skdKeys, marked)
	}
	if len(otherKeys) != 0 {
		t.Fatalf("other keys = %q, want none", otherKeys)
	}
}

func TestSyncAuthorisedKeysOverrideDeletesUnmanaged(t *testing.T) {
	dir := setup(t)
	keysPath := config.PathString(filepath.Join(dir, "authorized_keys"))

	// The file holds a key that is not managed by SKD and a previous
	// copy of a still managed key; the key log holds the managed set.
	writeFileLines(t, keysPath.String(), []string{userKey, keyOneMarked})
	writeFileLines(t, constants.KeyLogPath, []string{keyOne})

	if err := SyncAuthorisedKeys(keysPath, []string{keyOne, keyTwo}, true); err != nil {
		t.Fatal(err)
	}

	// The unmanaged key is gone; the managed keys are the whole file,
	// in fetch order, each marked with the SKD comment prefix.
	want := []string{keyOneMarked, keyTwoMarked}
	if got := readLines(t, keysPath.String()); !slices.Equal(got, want) {
		t.Fatalf("got lines %q, want %q", got, want)
	}

	// The key log records the new managed set.
	if got := ReadKeyLog(); !slices.Equal(got, []string{keyOne, keyTwo}) {
		t.Fatalf("key log = %q, want [keyOne keyTwo]", got)
	}
}

func TestSyncAuthorisedKeysAppendKeepsUnmanagedBelow(t *testing.T) {
	dir := setup(t)
	keysPath := config.PathString(filepath.Join(dir, "authorized_keys"))

	writeFileLines(t, keysPath.String(), []string{userKey, keyOneMarked})
	writeFileLines(t, constants.KeyLogPath, []string{keyOne})

	// Fetched in an order that differs from the file, to prove the
	// fetch order is what gets written.
	if err := SyncAuthorisedKeys(keysPath, []string{keyTwo, keyOne}, false); err != nil {
		t.Fatal(err)
	}

	// The managed keys sit above the unmanaged one, which is kept
	// untouched.
	want := []string{keyTwoMarked, keyOneMarked, userKey}
	if got := readLines(t, keysPath.String()); !slices.Equal(got, want) {
		t.Fatalf("got lines %q, want %q", got, want)
	}

	if got := ReadKeyLog(); !slices.Equal(got, []string{keyTwo, keyOne}) {
		t.Fatalf("key log = %q, want [keyTwo keyOne]", got)
	}
}

func TestSyncAuthorisedKeysRemovesDroppedKeys(t *testing.T) {
	tests := []struct {
		name     string
		override bool
		want     []string
	}{
		{
			name:     "append keeps unmanaged keys",
			override: false,
			want:     []string{keyTwoMarked, userKey},
		},
		{
			name:     "override deletes unmanaged keys",
			override: true,
			want:     []string{keyTwoMarked},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := setup(t)
			keysPath := config.PathString(filepath.Join(dir, "authorized_keys"))

			// SKD managed two keys, but the key server now only
			// provides the second one.
			writeFileLines(t, keysPath.String(), []string{keyOneMarked, userKey, keyTwoMarked})
			writeFileLines(t, constants.KeyLogPath, []string{keyOne, keyTwo})

			if err := SyncAuthorisedKeys(keysPath, []string{keyTwo}, tt.override); err != nil {
				t.Fatal(err)
			}

			// The dropped key is removed from the file in both modes.
			if got := readLines(t, keysPath.String()); !slices.Equal(got, tt.want) {
				t.Fatalf("got lines %q, want %q", got, tt.want)
			}
			if got := ReadKeyLog(); !slices.Equal(got, []string{keyTwo}) {
				t.Fatalf("key log = %q, want [keyTwo]", got)
			}
		})
	}
}

func TestSyncAuthorisedKeysCreatesMissingFile(t *testing.T) {
	dir := setup(t)
	// The parent directory does not exist yet either.
	keysPath := config.PathString(filepath.Join(dir, ".ssh", "authorized_keys"))

	if err := SyncAuthorisedKeys(keysPath, []string{keyOne}, false); err != nil {
		t.Fatal(err)
	}

	want := []string{keyOneMarked}
	if got := readLines(t, keysPath.String()); !slices.Equal(got, want) {
		t.Fatalf("got lines %q, want %q", got, want)
	}
	if got := ReadKeyLog(); !slices.Equal(got, []string{keyOne}) {
		t.Fatalf("key log = %q, want [keyOne]", got)
	}

	// The file is created with the permissions expected of an
	// authorised keys file.
	info, err := os.Stat(keysPath.String())
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != constants.ExpectedAuthorisedKeysPermissions {
		t.Errorf("permissions = %o, want %o", info.Mode().Perm(), constants.ExpectedAuthorisedKeysPermissions)
	}
}

// Regression: an earlier version sized the new file from the number of
// lines already on disk, so fetching more keys than the file held
// panicked with an index out of range (always, on a fresh machine).
func TestSyncAuthorisedKeysMoreFetchedKeysThanFileLines(t *testing.T) {
	dir := setup(t)
	keysPath := config.PathString(filepath.Join(dir, "authorized_keys"))

	// One line on disk, three keys fetched: all three must be written.
	writeFileLines(t, keysPath.String(), []string{userKey})

	if err := SyncAuthorisedKeys(keysPath, []string{keyOne, keyTwo, userKey}, true); err != nil {
		t.Fatal(err)
	}

	want := []string{keyOneMarked, keyTwoMarked, userKeyMarked}
	if got := readLines(t, keysPath.String()); !slices.Equal(got, want) {
		t.Fatalf("got lines %q, want %q", got, want)
	}
}

func TestSyncAuthorisedKeysIdempotent(t *testing.T) {
	dir := setup(t)
	keysPath := config.PathString(filepath.Join(dir, "authorized_keys"))

	if err := SyncAuthorisedKeys(keysPath, []string{keyOne, keyTwo}, true); err != nil {
		t.Fatal(err)
	}
	// A second sync with the same keys must not duplicate anything.
	if err := SyncAuthorisedKeys(keysPath, []string{keyOne, keyTwo}, true); err != nil {
		t.Fatal(err)
	}

	want := []string{keyOneMarked, keyTwoMarked}
	if got := readLines(t, keysPath.String()); !slices.Equal(got, want) {
		t.Fatalf("got lines %q, want %q", got, want)
	}
}

// An empty fetch is a valid state: the key server provides no keys.
// Override empties the file of managed keys, append leaves whatever
// SKD does not manage.
func TestSyncAuthorisedKeysEmptyFetch(t *testing.T) {
	t.Run("override clears managed keys", func(t *testing.T) {
		dir := setup(t)
		keysPath := config.PathString(filepath.Join(dir, "authorized_keys"))

		// The key log records the managed key, so the sync knows the
		// marked line is a stale copy of a dropped key.
		writeFileLines(t, keysPath.String(), []string{keyOneMarked, userKey})
		writeFileLines(t, constants.KeyLogPath, []string{keyOne})
		if err := SyncAuthorisedKeys(keysPath, nil, true); err != nil {
			t.Fatal(err)
		}

		if got := readLines(t, keysPath.String()); len(got) != 0 {
			t.Fatalf("got lines %q, want an empty file", got)
		}
		if got := ReadKeyLog(); len(got) != 0 {
			t.Fatalf("key log = %q, want empty", got)
		}
	})

	t.Run("append keeps unmanaged keys", func(t *testing.T) {
		dir := setup(t)
		keysPath := config.PathString(filepath.Join(dir, "authorized_keys"))

		writeFileLines(t, keysPath.String(), []string{keyOneMarked, userKey})
		writeFileLines(t, constants.KeyLogPath, []string{keyOne})
		if err := SyncAuthorisedKeys(keysPath, nil, false); err != nil {
			t.Fatal(err)
		}

		want := []string{userKey}
		if got := readLines(t, keysPath.String()); !slices.Equal(got, want) {
			t.Fatalf("got lines %q, want %q", got, want)
		}
		if got := ReadKeyLog(); len(got) != 0 {
			t.Fatalf("key log = %q, want empty", got)
		}
	})
}

// The headline behaviour of the key-log-driven classification: a
// stale copy of a dropped key is removed even when its comment does
// not carry the SKD prefix — the comment is never consulted.
func TestSyncAuthorisedKeysRemovesDroppedKeysWithoutPrefix(t *testing.T) {
	dir := setup(t)
	keysPath := config.PathString(filepath.Join(dir, "authorized_keys"))

	// SKD managed keyOne (raw line left in the file, e.g. the comment
	// was edited); the key server now only provides keyTwo.
	writeFileLines(t, keysPath.String(), []string{keyOne, userKey})
	writeFileLines(t, constants.KeyLogPath, []string{keyOne})

	if err := SyncAuthorisedKeys(keysPath, []string{keyTwo}, false); err != nil {
		t.Fatal(err)
	}

	want := []string{keyTwoMarked, userKey}
	if got := readLines(t, keysPath.String()); !slices.Equal(got, want) {
		t.Fatalf("got lines %q, want %q", got, want)
	}
}

// The flip side of trusting the key log: if the log is lost, SKD can
// no longer tell its own stale copies from the user's keys, and the
// previously managed line is treated like any other unmanaged key.
func TestSyncAuthorisedKeysKeyLogIsTheReference(t *testing.T) {
	dir := setup(t)
	keysPath := config.PathString(filepath.Join(dir, "authorized_keys"))

	// The line carries the prefix, but no key log exists to say SKD
	// manages that key.
	writeFileLines(t, keysPath.String(), []string{keyOneMarked})

	if err := SyncAuthorisedKeys(keysPath, []string{keyTwo}, false); err != nil {
		t.Fatal(err)
	}

	want := []string{keyTwoMarked, keyOneMarked}
	if got := readLines(t, keysPath.String()); !slices.Equal(got, want) {
		t.Fatalf("got lines %q, want %q", got, want)
	}
}

// A key that is new on the key server but already sits in the file
// (e.g. the user added it themselves) is written on top and its manual
// copy is kept below for one update; once the key log records the
// key, the next update recognises and replaces the manual copy.
func TestSyncAuthorisedKeysReconcilesManualCopyOfNewKey(t *testing.T) {
	dir := setup(t)
	keysPath := config.PathString(filepath.Join(dir, "authorized_keys"))

	// keyTwo sits in the file already; the key server starts
	// providing it.
	writeFileLines(t, keysPath.String(), []string{keyTwo, userKey})
	if err := SyncAuthorisedKeys(keysPath, []string{keyTwo}, false); err != nil {
		t.Fatal(err)
	}

	want := []string{keyTwoMarked, keyTwo, userKey}
	if got := readLines(t, keysPath.String()); !slices.Equal(got, want) {
		t.Fatalf("after first sync: got lines %q, want %q", got, want)
	}

	// The next sync must not keep the duplicate.
	if err := SyncAuthorisedKeys(keysPath, []string{keyTwo}, false); err != nil {
		t.Fatal(err)
	}
	want = []string{keyTwoMarked, userKey}
	if got := readLines(t, keysPath.String()); !slices.Equal(got, want) {
		t.Fatalf("after second sync: got lines %q, want %q", got, want)
	}
}

// One unparseable line from the key server must not block the valid
// keys; the bad key is skipped (with a warning) instead of failing the
// update, and the key log records only what was actually written.
func TestSyncAuthorisedKeysSkipsUnparseableKeys(t *testing.T) {
	dir := setup(t)
	keysPath := config.PathString(filepath.Join(dir, "authorized_keys"))

	if err := SyncAuthorisedKeys(keysPath, []string{invalidKey, keyOne}, true); err != nil {
		t.Fatalf("expected the unparseable key to be skipped, got error: %v", err)
	}

	want := []string{keyOneMarked}
	if got := readLines(t, keysPath.String()); !slices.Equal(got, want) {
		t.Fatalf("got lines %q, want %q", got, want)
	}
	if got := ReadKeyLog(); !slices.Equal(got, []string{keyOne}) {
		t.Fatalf("key log = %q, want [keyOne]: skipped keys are not managed", got)
	}
}

// The key log is bookkeeping: if it cannot be updated the authorised
// keys file has still been written, and the sync reports success.
func TestSyncAuthorisedKeysKeyLogWriteFailure(t *testing.T) {
	dir := setup(t)
	keysPath := config.PathString(filepath.Join(dir, "authorized_keys"))

	// A directory cannot be written to as a file.
	if err := os.Mkdir(constants.KeyLogPath, 0o755); err != nil {
		t.Fatal(err)
	}

	if err := SyncAuthorisedKeys(keysPath, []string{keyOne}, false); err != nil {
		t.Fatalf("the sync must succeed even if the key log cannot be updated, got %v", err)
	}

	want := []string{keyOneMarked}
	if got := readLines(t, keysPath.String()); !slices.Equal(got, want) {
		t.Fatalf("got lines %q, want %q", got, want)
	}
}
