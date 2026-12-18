package skd

import (
	"os"
	"strings"
	"testing"
)

// Real public keys (generated with ssh-keygen) used as test fixtures.
// They must be parseable by ssh.ParseAuthorizedKey, which
// insertSKDCommentPrefix uses to rewrite every managed key.
const (
	keyOne = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIPjXCBi5RNi+4uRfM6UC2LDyykr0qr9xLmhD2y2+mB+0 skd-test-one"
	keyTwo = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIKjGqcr1FcF6wuLs10IJ5L8xhfgMhMzRkK1LRx1Rjqie skd-test-two"

	// keyTwo without its comment, to cover keys that have no comment
	// at all.
	keyTwoNoComment = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIKjGqcr1FcF6wuLs10IJ5L8xhfgMhMzRkK1LRx1Rjqie"

	// A key that is not managed by SKD (a user's own key).
	userKey = "ssh-rsa AAAAB3NzaC1yc2EAAAADAQABAAAAgQCvWokvu8OowCPod3wOlX4I0Uzw4r7IapoGzfUe4mGTIOABcZhg83dQFF8XnzTwW96ZjuvCEecFGOIzhMSFmccgl4C8GulOurfBOrobY/khwisSI7wXXdVVgJW9Yr+0BoNAd2SX5o3NRTG1ybSBQvxriTd7mIdMCjot5KsC7X/LxQ== user@laptop"

	// A line that no key parser accepts.
	invalidKey = "not a key at all"
)

// The exact lines insertSKDCommentPrefix produces for the fixtures,
// pinned so the on-disk format does not silently change.
const (
	keyOneMarked  = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIPjXCBi5RNi+4uRfM6UC2LDyykr0qr9xLmhD2y2+mB+0 SKD_MANAGED:skd-test-one"
	keyTwoMarked  = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIKjGqcr1FcF6wuLs10IJ5L8xhfgMhMzRkK1LRx1Rjqie SKD_MANAGED:skd-test-two"
	userKeyMarked = "ssh-rsa AAAAB3NzaC1yc2EAAAADAQABAAAAgQCvWokvu8OowCPod3wOlX4I0Uzw4r7IapoGzfUe4mGTIOABcZhg83dQFF8XnzTwW96ZjuvCEecFGOIzhMSFmccgl4C8GulOurfBOrobY/khwisSI7wXXdVVgJW9Yr+0BoNAd2SX5o3NRTG1ybSBQvxriTd7mIdMCjot5KsC7X/LxQ== SKD_MANAGED:user@laptop"
)

// setup returns a fresh temp directory, made the working directory for
// the test so the key log (which lives beside the binary) is written
// there instead of in the repository.
func setup(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	chdir(t, dir)
	return dir
}

// chdir switches to dir for the duration of the test and restores the
// previous working directory afterwards.
func chdir(t *testing.T, dir string) {
	t.Helper()
	previous, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chdir(previous) })
}

// writeFileLines writes lines to the file at path, one per line.
func writeFileLines(t *testing.T, path string, lines []string) {
	t.Helper()
	content := &strings.Builder{}
	for _, line := range lines {
		content.WriteString(line + "\n")
	}
	if err := os.WriteFile(path, []byte(content.String()), 0o600); err != nil {
		t.Fatal(err)
	}
}

// readLines returns the non-empty trimmed lines of the file at path.
func readLines(t *testing.T, path string) []string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, line := range strings.Split(string(data), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}
