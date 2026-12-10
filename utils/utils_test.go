package utils

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jiawei2912/SimpleKeyDistribution/constants"
)

func TestGetDiffBetweenLists(t *testing.T) {
	tests := []struct {
		name      string
		arr1      []string
		arr2      []string
		wantOnly1 []string
		wantOnly2 []string
	}{
		{
			name: "both empty",
		},
		{
			name: "identical lists",
			arr1: []string{"a", "b"},
			arr2: []string{"a", "b"},
		},
		{
			name:      "disjoint",
			arr1:      []string{"a"},
			arr2:      []string{"b"},
			wantOnly1: []string{"a"},
			wantOnly2: []string{"b"},
		},
		{
			name:      "overlap",
			arr1:      []string{"a", "b", "c"},
			arr2:      []string{"b", "c", "d"},
			wantOnly1: []string{"a"},
			wantOnly2: []string{"d"},
		},
		{
			name:      "one empty",
			arr1:      []string{"a", "b"},
			wantOnly1: []string{"a", "b"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			onlyIn1, onlyIn2 := GetDiffBetweenLists(tt.arr1, tt.arr2)
			if !slices.Equal(onlyIn1, tt.wantOnly1) {
				t.Errorf("onlyIn1 = %q, want %q", onlyIn1, tt.wantOnly1)
			}
			if !slices.Equal(onlyIn2, tt.wantOnly2) {
				t.Errorf("onlyIn2 = %q, want %q", onlyIn2, tt.wantOnly2)
			}
		})
	}
}

func TestGetIntersectionOfLists(t *testing.T) {
	tests := []struct {
		name string
		arr1 []string
		arr2 []string
		want []string
	}{
		{
			name: "both empty",
		},
		{
			name: "identical lists",
			arr1: []string{"a", "b"},
			arr2: []string{"a", "b"},
			want: []string{"a", "b"},
		},
		{
			name: "partial overlap keeps arr2 order",
			arr1: []string{"c", "a", "d", "b"},
			arr2: []string{"b", "c", "e"},
			want: []string{"b", "c"},
		},
		{
			name: "disjoint",
			arr1: []string{"a"},
			arr2: []string{"b"},
		},
		{
			name: "one empty",
			arr1: []string{"a", "b"},
			arr2: []string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := GetIntersectionOfLists(tt.arr1, tt.arr2); !slices.Equal(got, tt.want) {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestIsLocalhost(t *testing.T) {
	for _, host := range []string{"localhost", "127.0.0.1", "::1"} {
		if !IsLocalhost(host) {
			t.Errorf("IsLocalhost(%q) = false, want true", host)
		}
	}
	for _, host := range []string{"", "example.com", "10.0.0.1", "LOCALHOST"} {
		if IsLocalhost(host) {
			t.Errorf("IsLocalhost(%q) = true, want false", host)
		}
	}
}

func TestGetUserHomeDir(t *testing.T) {
	home, err := GetUserHomeDir()
	if err != nil {
		t.Fatalf("GetUserHomeDir: %v", err)
	}
	if home == "" {
		t.Fatal("GetUserHomeDir returned an empty home directory")
	}
	if !filepath.IsAbs(home) {
		t.Errorf("GetUserHomeDir = %q, want an absolute path", home)
	}
}

func TestGetUserServiceFilePath(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "/tmp/skd-xdg-home")

	path, err := GetUserServiceFilePath()
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join("/tmp/skd-xdg-home", "systemd", "user"); path != want {
		t.Fatalf("GetUserServiceFilePath = %q, want %q", path, want)
	}
}

// Without XDG_CONFIG_HOME the directory is derived from the user's home
// directory. This guards against the inverted condition that made the
// success case return an error instead.
func TestGetUserServiceFilePathViaHomeDir(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "")

	path, err := GetUserServiceFilePath()
	if err != nil {
		t.Fatalf("GetUserServiceFilePath must not fail when the home directory is known: %v", err)
	}
	if !filepath.IsAbs(path) {
		t.Errorf("GetUserServiceFilePath = %q, want an absolute path", path)
	}
	if !strings.HasSuffix(path, constants.SystemServiceRelDirectory) {
		t.Errorf("GetUserServiceFilePath = %q, want it to end in %q", path, constants.SystemServiceRelDirectory)
	}
}

func TestReadFileLines(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "file.txt")

	// Blank lines are dropped and the rest are trimmed.
	if err := os.WriteFile(path, []byte("  one \n\ntwo\n\nthree  \n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := ReadFileLines(path); err != nil {
		t.Fatal(err)
	} else if want := []string{"one", "two", "three"}; !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}

	// A file without a trailing newline is still split into lines.
	if err := os.WriteFile(path, []byte("one\ntwo"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := ReadFileLines(path); err != nil {
		t.Fatal(err)
	} else if want := []string{"one", "two"}; !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestReadFileLinesMissingFile(t *testing.T) {
	// A missing file yields no lines and no error: callers treat it
	// as "nothing there yet".
	got, err := ReadFileLines(filepath.Join(t.TempDir(), "does-not-exist"))
	if err != nil {
		t.Fatalf("ReadFileLines on a missing file: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("got %q, want no lines", got)
	}
}

func TestWriteFileLines(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "file.txt")

	if err := WriteFileLines(path, []string{"one", "two"}, 0o600); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if want := "one\ntwo\n"; string(data) != want {
		t.Fatalf("file content = %q, want %q", string(data), want)
	}

	// The file is created with the requested permissions.
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("permissions = %o, want 600", info.Mode().Perm())
	}

	// An existing file is truncated, not appended to.
	if err := WriteFileLines(path, []string{"three"}, 0o600); err != nil {
		t.Fatal(err)
	}
	data, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if want := "three\n"; string(data) != want {
		t.Fatalf("file content after rewrite = %q, want %q", string(data), want)
	}
}
