package skd

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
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
