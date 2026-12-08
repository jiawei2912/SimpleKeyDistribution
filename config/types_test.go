package config

import (
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestPositiveIntUnmarshalYAML(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    int
		wantErr string // empty means the value must unmarshal
	}{
		{name: "positive", input: "5", want: 5},
		{name: "large", input: "300", want: 300},
		{name: "zero", input: "0", wantErr: "value must be positive"},
		{name: "negative", input: "-1", wantErr: "value must be positive"},
		{name: "not a number", input: "abc", wantErr: "invalid positive integer"},
		{name: "float", input: "1.5", wantErr: "invalid positive integer"},
		{name: "boolean", input: "true", wantErr: "invalid positive integer"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var p PositiveInt
			err := yaml.Unmarshal([]byte(tt.input), &p)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if got := p.Int(); got != tt.want {
					t.Fatalf("Int() = %d, want %d", got, tt.want)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("got %v, want an error containing %q", err, tt.wantErr)
			}
		})
	}
}

func TestNonNegativeIntUnmarshalYAML(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    int
		wantErr string // empty means the value must unmarshal
	}{
		{name: "positive", input: "5", want: 5},
		{name: "zero", input: "0", want: 0},
		{name: "large", input: "900", want: 900},
		{name: "negative", input: "-1", wantErr: "value must be non-negative"},
		{name: "not a number", input: "abc", wantErr: "invalid non-negative integer"},
		{name: "float", input: "1.5", wantErr: "invalid non-negative integer"},
		{name: "boolean", input: "true", wantErr: "invalid non-negative integer"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var n NonNegativeInt
			err := yaml.Unmarshal([]byte(tt.input), &n)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if got := n.Int(); got != tt.want {
					t.Fatalf("Int() = %d, want %d", got, tt.want)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("got %v, want an error containing %q", err, tt.wantErr)
			}
		})
	}
}

func TestURLStringUnmarshalYAML(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr string // empty means the value must unmarshal
	}{
		{name: "https", input: "https://example.com/keys.txt", want: "https://example.com/keys.txt"},
		{name: "http localhost with port", input: "http://127.0.0.1:8080/keys.txt", want: "http://127.0.0.1:8080/keys.txt"},
		{name: "empty", input: `""`, want: ""},
		{name: "missing scheme", input: "example.com/keys.txt", wantErr: "missing scheme"},
		{name: "not a string", input: "42", wantErr: "invalid URL string"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var u URLString
			err := yaml.Unmarshal([]byte(tt.input), &u)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if got := u.String(); got != tt.want {
					t.Fatalf("String() = %q, want %q", got, tt.want)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("got %v, want an error containing %q", err, tt.wantErr)
			}
		})
	}
}

func TestPathStringUnmarshalYAML(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr string // empty means the value must unmarshal
	}{
		{name: "relative path", input: ".ssh/authorized_keys", want: ".ssh/authorized_keys"},
		{name: "absolute path", input: "/home/user/.ssh/authorized_keys", want: "/home/user/.ssh/authorized_keys"},
		{name: "empty", input: `""`, want: ""},
		// A single backslash is a legal character in a POSIX file
		// name; only doubled backslashes are rejected.
		{name: "single backslash", input: `'a\b'`, want: `a\b`},
		{name: "consecutive backslashes", input: `'a\\b'`, wantErr: "contains consecutive backslashes"},
		{name: "consecutive forward slashes", input: `"a//b"`, wantErr: "contains consecutive forward slashes"},
		{name: "control character", input: `"a\tb"`, wantErr: "contains control character"},
		{name: "illegal character", input: `"a<b"`, wantErr: "contains illegal path character"},
		{name: "colon", input: `"a:b"`, wantErr: "contains illegal path character"},
		{name: "not a string", input: "42", wantErr: "invalid path string"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var p PathString
			err := yaml.Unmarshal([]byte(tt.input), &p)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if got := p.String(); got != tt.want {
					t.Fatalf("String() = %q, want %q", got, tt.want)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("got %v, want an error containing %q", err, tt.wantErr)
			}
		})
	}
}

func TestPathStringIsAbsolute(t *testing.T) {
	var p PathString
	if p.IsAbsolute() {
		t.Error("an empty path must not report as absolute")
	}
	if err := yaml.Unmarshal([]byte(".ssh/authorized_keys"), &p); err != nil {
		t.Fatal(err)
	}
	if p.IsAbsolute() {
		t.Errorf("IsAbsolute(%q) = true, want false", p)
	}
	if err := yaml.Unmarshal([]byte("/home/user/.ssh/authorized_keys"), &p); err != nil {
		t.Fatal(err)
	}
	if !p.IsAbsolute() {
		t.Errorf("IsAbsolute(%q) = false, want true", p)
	}
}

func TestTypesUnmarshalThroughConfig(t *testing.T) {
	// The custom types must fire when unmarshalling a whole config.
	const conf = `basic:
    timer_interval_seconds: -5
key_server:
    url: keys.example.com/keys.txt
`
	var cfg yamlConfig
	err := yaml.Unmarshal([]byte(conf), &cfg)
	if err == nil {
		t.Fatal("expected an error for a negative interval and a URL without a scheme")
	}
}
