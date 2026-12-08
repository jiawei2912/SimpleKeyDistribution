package monitor

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"github.com/jiawei2912/SimpleKeyDistribution/config"
	"github.com/jiawei2912/SimpleKeyDistribution/constants"
)

// Real public keys (generated with ssh-keygen) used as test fixtures.
const (
	validPublicKeyOne = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIPjXCBi5RNi+4uRfM6UC2LDyykr0qr9xLmhD2y2+mB+0 skd-test-one"
	validPublicKeyTwo = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIKjGqcr1FcF6wuLs10IJ5L8xhfgMmMzRkK1LRx1Rjqie skd-test-two"

	// Looks like a public key but is rejected by ssh-keygen.
	invalidPublicKey = "ssh-ed25519 AAAAnot-a-real-public-key skd-test"
)

func TestPollKeyServerValidatesKeysAndNotifies(t *testing.T) {
	// Blank lines and duplicates are dropped; the invalid key is only
	// dropped when ssh-keygen is available.
	body := "\n" + validPublicKeyOne + "\n" + invalidPublicKey + "\n" + validPublicKeyOne + "\n\n"
	m, ch := newTestMonitor(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(body))
	}))

	m.pollKeyServer()

	if !notified(t, ch) {
		t.Fatal("expected a notification after the first poll")
	}

	// The keys keep the order they appear in the file.
	want := []string{validPublicKeyOne}
	if !sshKeygenAvailable(t) {
		// Without ssh-keygen the invalid key cannot be filtered out.
		want = []string{validPublicKeyOne, invalidPublicKey}
	}
	if got := m.GetKeys(); !slices.Equal(got, want) {
		t.Fatalf("got keys %v, want %v", got, want)
	}
}

func TestPollKeyServerUnchangedKeysDoNotNotify(t *testing.T) {
	m, _ := newTestMonitor(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(validPublicKeyOne + "\n"))
	}))

	m.pollKeyServer()

	ch := m.Subscribe()
	m.pollKeyServer()
	if notified(t, ch) {
		t.Fatal("expected no notification when the keys are unchanged")
	}
}

func TestPollKeyServerNotifiesWhenKeysChange(t *testing.T) {
	handler := &mutableBody{body: []byte(validPublicKeyOne + "\n")}
	m, _ := newTestMonitor(t, handler)

	m.pollKeyServer()

	handler.set([]byte(validPublicKeyOne + "\n" + validPublicKeyTwo + "\n"))

	ch := m.Subscribe()
	m.pollKeyServer()
	if !notified(t, ch) {
		t.Fatal("expected a notification when the key set changes")
	}

	got := m.GetKeys()
	if len(got) != 2 || !slices.Contains(got, validPublicKeyOne) || !slices.Contains(got, validPublicKeyTwo) {
		t.Fatalf("got keys %v, want both valid keys", got)
	}
}

func TestPollKeyServerErrorKeepsPreviousKeys(t *testing.T) {
	handler := &mutableBody{body: []byte(validPublicKeyOne + "\n")}
	m, _ := newTestMonitor(t, handler)

	m.pollKeyServer()

	handler.failWith(http.StatusInternalServerError)

	ch := m.Subscribe()
	m.pollKeyServer()
	if notified(t, ch) {
		t.Fatal("expected no notification when the fetch fails")
	}
	if got := m.GetKeys(); !slices.Equal(got, []string{validPublicKeyOne}) {
		t.Fatalf("previous keys should be kept when the fetch fails, got %v", got)
	}
}

func TestPollKeyServerRejectsNonUTF8Response(t *testing.T) {
	m, ch := newTestMonitor(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte{0xff, 0xfe, 0xfd})
	}))

	m.pollKeyServer()

	if notified(t, ch) {
		t.Fatal("expected no notification for a malformed response")
	}
	if got := m.GetKeys(); len(got) != 0 {
		t.Fatalf("expected no keys from a malformed response, got %v", got)
	}
}

func TestPollKeyServerKeepsFileOrder(t *testing.T) {
	// The fetched keys must keep the order of the file they came from,
	// deduplicated by first occurrence.
	body := validPublicKeyTwo + "\n" + validPublicKeyOne + "\n" + validPublicKeyTwo + "\n"
	m, _ := newTestMonitor(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(body))
	}))

	m.pollKeyServer()

	if got := m.GetKeys(); !slices.Equal(got, []string{validPublicKeyTwo, validPublicKeyOne}) {
		t.Fatalf("got keys %v, want file order [two one]", got)
	}
}

func TestValidateKeysWithSSHKeygen(t *testing.T) {
	sshKeygen, err := exec.LookPath("ssh-keygen")
	if err != nil {
		t.Skip("ssh-keygen is not available on this system")
	}

	got := validateKeysWithSSHKeygen([]string{invalidPublicKey, validPublicKeyOne}, sshKeygen)
	if !slices.Equal(got, []string{validPublicKeyOne}) {
		t.Fatalf("got keys %v, want only the valid key", got)
	}
}

// Regression: prevFetchedKeys is written by the poll and read by
// GetKeys from other goroutines (the update loop, including its retry
// path). Unsynchronized, that is a data race caught by -race.
func TestGetKeysConcurrentWithPoll(t *testing.T) {
	handler := &mutableBody{body: []byte(validPublicKeyOne + "\n")}
	m, _ := newTestMonitor(t, handler)

	// Phase one: a storm of reads around the first poll, which
	// writes the initial keys.
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 100; i++ {
			m.GetKeys()
		}
	}()
	m.pollKeyServer()
	<-done

	// Phase two: another read storm around a poll that writes a new
	// key set, so the read can overlap the slice replacement.
	handler.set([]byte(validPublicKeyTwo + "\n"))
	done = make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 100; i++ {
			m.GetKeys()
		}
	}()
	m.pollKeyServer()
	<-done

	if got := m.GetKeys(); len(got) != 1 || got[0] != validPublicKeyTwo {
		t.Fatalf("got keys %v, want [validPublicKeyTwo]", got)
	}
}

// newTestMonitor returns a Monitor whose key server is an httptest server
// backed by handler, plus a subscription taken before any polling (the
// Notifier must have a subscriber before Notify is called).
func newTestMonitor(t *testing.T, handler http.Handler) (*Monitor, <-chan struct{}) {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	cfg := loadTestConfig(t, server.URL)
	m := NewMonitor(&cfg)
	return m, m.Subscribe()
}

// loadTestConfig writes a conf.yaml pointing the key server at
// keyServerURL, makes its directory the working directory, and loads it
// through the config manager, exactly like the program does at startup.
// The monitor reads the config through the manager, so the values cannot
// be constructed directly here.
func loadTestConfig(t *testing.T, keyServerURL string) config.Config {
	t.Helper()
	conf := "basic:\n    timer_interval_seconds: 60\nkey_server:\n    url: " + keyServerURL + "\n"

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, constants.ConfigPath), []byte(conf), 0o600); err != nil {
		t.Fatal(err)
	}
	chdir(t, dir)

	if err := config.GetManager().Reload(); err != nil {
		t.Fatalf("failed to load test config: %v", err)
	}
	cfg, _, err := config.GetManager().GetConfig()
	if err != nil {
		t.Fatalf("failed to load test config: %v", err)
	}
	return cfg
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

// notified reports whether the notification channel has been closed,
// without blocking.
func notified(t *testing.T, ch <-chan struct{}) bool {
	t.Helper()
	select {
	case <-ch:
		return true
	default:
		return false
	}
}

func sshKeygenAvailable(t *testing.T) bool {
	t.Helper()
	_, err := exec.LookPath("ssh-keygen")
	return err == nil
}

// mutableBody serves configurable content and can be made to fail.
type mutableBody struct {
	mu     sync.Mutex
	body   []byte
	status int
}

func (h *mutableBody) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.status != 0 {
		w.WriteHeader(h.status)
		return
	}
	w.Write(h.body)
}

func (h *mutableBody) set(body []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.body = body
}

func (h *mutableBody) failWith(status int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.status = status
}
