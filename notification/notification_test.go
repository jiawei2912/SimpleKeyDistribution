package notification

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jiawei2912/SimpleKeyDistribution/config"
	"github.com/jiawei2912/SimpleKeyDistribution/constants"
)

func TestSendWebhookNotification(t *testing.T) {
	var (
		received      map[string]any
		receivedCount int
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedCount++
		if ct := r.Header.Get("Content-Type"); ct != "application/json" {
			t.Errorf("Content-Type = %q, want application/json", ct)
		}
		if err := json.NewDecoder(r.Body).Decode(&received); err != nil {
			t.Errorf("invalid JSON payload: %v", err)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	loadTestConfig(t, `basic:
    timer_interval_seconds: 60
key_server:
    url: https://example.com/keys.txt
    fetch_timeout_seconds: 30
webhook:
    enabled: true
    host_name: test-host
    url: `+server.URL+`
`)

	if errMsg := SendWebhookNotification("keys updated", "success"); errMsg != "" {
		t.Fatalf("unexpected error: %s", errMsg)
	}

	if receivedCount != 1 {
		t.Fatalf("webhook called %d times, want 1", receivedCount)
	}
	if received["hostname"] != "test-host" {
		t.Errorf("hostname = %v, want test-host", received["hostname"])
	}
	if received["message"] != "keys updated" {
		t.Errorf("message = %v, want keys updated", received["message"])
	}
	if received["status"] != "success" {
		t.Errorf("status = %v, want success", received["status"])
	}
}

func TestSendWebhookNotificationEmptyStatus(t *testing.T) {
	var received map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&received)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	loadTestConfig(t, `basic:
    timer_interval_seconds: 60
key_server:
    url: https://example.com/keys.txt
    fetch_timeout_seconds: 30
webhook:
    enabled: true
    host_name: test-host
    url: `+server.URL+`
`)

	if errMsg := SendWebhookNotification("keys updated", ""); errMsg != "" {
		t.Fatalf("unexpected error: %s", errMsg)
	}
	if _, ok := received["status"]; ok {
		t.Errorf("status should be omitted, got %v", received["status"])
	}
}

func TestSendWebhookNotificationMissingURL(t *testing.T) {
	// A webhook enabled without a URL cannot even be loaded (the config
	// validation refuses it), so the guard is exercised with the
	// webhook left empty: sending must still report the missing URL
	// instead of sending a request.
	loadTestConfig(t, `basic:
    timer_interval_seconds: 60
key_server:
    url: https://example.com/keys.txt
    fetch_timeout_seconds: 30
`)

	errMsg := SendWebhookNotification("keys updated", "success")
	if errMsg != "Webhook URL not provided." {
		t.Fatalf("got %q, want webhook URL missing error", errMsg)
	}
}

func TestSendWebhookNotificationHTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer server.Close()

	loadTestConfig(t, `basic:
    timer_interval_seconds: 60
key_server:
    url: https://example.com/keys.txt
    fetch_timeout_seconds: 30
webhook:
    enabled: true
    host_name: test-host
    url: `+server.URL+`
`)

	errMsg := SendWebhookNotification("keys updated", "error")
	if errMsg == "" {
		t.Fatal("expected an error for a failing webhook")
	}
	if !strings.Contains(errMsg, "HTTP error occurred while sending webhook") {
		t.Fatalf("got %q, want an HTTP error", errMsg)
	}
}

// loadTestConfig writes the given conf.yaml content into a temporary
// directory, makes it the working directory, and loads it through the
// config manager, exactly like the program does at startup.
func loadTestConfig(t *testing.T, confYAML string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, constants.ConfigPath), []byte(confYAML), 0o600); err != nil {
		t.Fatal(err)
	}
	chdir(t, dir)
	if err := config.GetManager().Reload(); err != nil {
		t.Fatalf("failed to load test config: %v", err)
	}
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
