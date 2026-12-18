package monitor

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jiawei2912/SimpleKeyDistribution/config"
	"github.com/jiawei2912/SimpleKeyDistribution/constants"
)

// Real public keys (generated with ssh-keygen) used as test fixtures.
const (
	validPublicKeyOne = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIPjXCBi5RNi+4uRfM6UC2LDyykr0qr9xLmhD2y2+mB+0 skd-test-one"
	validPublicKeyTwo = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIKjGqcr1FcF6wuLs10IJ5L8xhfgMmMzRkK1LRx1Rjqie skd-test-two"

	// A valid key of a different type (ssh-rsa) than the ed25519
	// fixtures, to exercise the key type policy.
	rsaPublicKey = "ssh-rsa AAAAB3NzaC1yc2EAAAADAQABAAAAgQCvWokvu8OowCPod3wOlX4I0Uzw4r7IapoGzfUe4mGTIOABcZhg83dQFF8XnzTwW96ZjuvCEecFGOIzhMSFmccgl4C8GulOurfBOrobY/khwisSI7wXXdVVgJW9Yr+0BoNAd2SX5o3NRTG1ybSBQvxriTd7mIdMCjot5KsC7X/LxQ== user@laptop"

	// Looks like a public key but does not parse as one.
	invalidPublicKey = "ssh-ed25519 AAAAnot-a-real-public-key skd-test"
)

func TestPollKeyServerValidatesKeysAndNotifies(t *testing.T) {
	// Blank lines and duplicates are dropped, and the invalid key is
	// always filtered out by the built-in validation.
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

// A key server that accepts the connection but then never responds
// must not wedge the poll goroutine forever: the fetch is bounded by
// the configured timeout and fails like any other fetch error — the
// previous keys are kept and no notification fires. Without the
// timeout the daemon would sit on the stalled connection while looking
// healthy to systemd.
func TestPollKeyServerTimesOutOnUnresponsiveKeyServer(t *testing.T) {
	var stall atomic.Bool

	m, _ := newTestMonitorWithKeyServerYAML(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !stall.Load() {
			w.Write([]byte(validPublicKeyOne + "\n"))
			return
		}
		// Hold the response open until the client gives up: when the
		// fetch times out the client disconnects and the request
		// context is cancelled, so the handler returns on its own and
		// the test server can shut down without any test-side
		// release to coordinate.
		<-r.Context().Done()
	}), 1, "")

	m.pollKeyServer() // prime the keys with a responsive server

	stall.Store(true)

	ch := m.Subscribe()

	// The poll must return on its own within a sane bound instead of
	// waiting on the stalled server forever.
	done := make(chan struct{})
	go func() {
		defer close(done)
		m.pollKeyServer()
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the poll did not return; the fetch timeout did not bound the request")
	}

	if notified(t, ch) {
		t.Fatal("expected no notification when the fetch times out")
	}
	if got := m.GetKeys(); !slices.Equal(got, []string{validPublicKeyOne}) {
		t.Fatalf("previous keys should be kept when the fetch times out, got %v", got)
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

// A 200 response whose body is not blank but holds no valid keys — an
// HTML error page from a reverse proxy, a captive portal, a misrouted
// vhost — is not the key server deliberately withdrawing every key, so
// the previous keys are kept and nothing is synced.
func TestPollKeyServerRefusesWipeOnNonBlankResponseWithNoValidKeys(t *testing.T) {
	handler := &mutableBody{body: []byte(validPublicKeyOne + "\n")}
	m, _ := newTestMonitor(t, handler)

	m.pollKeyServer()

	handler.set([]byte("<html><body>Service temporarily unavailable</body></html>\n"))

	ch := m.Subscribe()
	m.pollKeyServer()
	if notified(t, ch) {
		t.Fatal("expected no notification when a non-blank response holds no valid keys")
	}
	if got := m.GetKeys(); !slices.Equal(got, []string{validPublicKeyOne}) {
		t.Fatalf("previous keys should be kept when no fetched key is valid, got %v", got)
	}
}

// A blank key file — truly empty or only whitespace — is the one
// deliberate way for the key server to withdraw all keys, so it must
// clear the keys rather than be mistaken for a malformed response.
func TestPollKeyServerBlankFileClearsKeys(t *testing.T) {
	handler := &mutableBody{body: []byte(validPublicKeyOne + "\n")}
	m, _ := newTestMonitor(t, handler)

	m.pollKeyServer()

	handler.set([]byte("\n \n\t\n"))

	ch := m.Subscribe()
	m.pollKeyServer()
	if !notified(t, ch) {
		t.Fatal("expected a notification when the key file goes blank")
	}
	if got := m.GetKeys(); len(got) != 0 {
		t.Fatalf("expected the keys to be cleared by a blank key file, got %v", got)
	}

	// A repeated blank file is not another change. Resubscribe first:
	// the previous notification channel is closed, and a closed
	// channel always reads as notified.
	ch = m.Subscribe()
	m.pollKeyServer()
	if notified(t, ch) {
		t.Fatal("expected no notification for an unchanged blank key file")
	}
}

// A key type policy that filters out every fetched key must not wipe
// the keys either: the key server sent a real, non-blank file.
func TestPollKeyServerRefusesWipeWhenPolicyFiltersAllKeys(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(validPublicKeyOne + "\n"))
	}))
	t.Cleanup(server.Close)

	// The monitor is primed with the ed25519 key it already manages,
	// but the config only allows ssh-rsa.
	cfg := loadTestConfig(t, server.URL, 30, "    allowed_ssh_key_types:\n        - ssh-rsa\n")
	primed := []string{validPublicKeyOne}
	m := NewMonitor(&cfg, primed)
	ch := m.Subscribe()

	m.pollKeyServer()

	if notified(t, ch) {
		t.Fatal("expected no notification when the policy filters every fetched key")
	}
	if got := m.GetKeys(); !slices.Equal(got, primed) {
		t.Fatalf("previous keys should be kept when the policy filters every fetched key, got %v", got)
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

// A monitor can be primed with the keys SKD already manages (read from
// the key log), so a restart starts from that state: GetKeys reports
// the primed keys immediately, and a first poll that fetches the same
// keys is not a change, so nothing is re-synced needlessly.
func TestNewMonitorPrimesPreviousKeys(t *testing.T) {
	primed := []string{validPublicKeyOne, validPublicKeyTwo}
	body := validPublicKeyOne + "\n" + validPublicKeyTwo + "\n"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)

	cfg := loadTestConfig(t, server.URL, 30, "")
	m := NewMonitor(&cfg, primed)
	ch := m.Subscribe()

	// The primed keys are available before any poll has run.
	if got := m.GetKeys(); !slices.Equal(got, primed) {
		t.Fatalf("got keys %v, want the primed keys %v", got, primed)
	}

	// The monitor must own its copy: mutating the caller's slice
	// afterwards cannot corrupt the primed state.
	primed[0] = validPublicKeyTwo
	if got := m.GetKeys(); !slices.Equal(got, []string{validPublicKeyOne, validPublicKeyTwo}) {
		t.Fatalf("primed keys alias the caller's slice: %v", got)
	}

	// A first poll that fetches the same keys is not a change.
	m.pollKeyServer()
	if notified(t, ch) {
		t.Fatal("notified on a poll that found no change against the primed keys")
	}

	// A real change still notifies and updates the keys.
	body = validPublicKeyOne + "\n"
	m.pollKeyServer()
	if !notified(t, ch) {
		t.Fatal("expected a notification when the keys change")
	}
	if got := m.GetKeys(); !slices.Equal(got, []string{validPublicKeyOne}) {
		t.Fatalf("got keys %v, want the newly fetched keys", got)
	}
}

// newPolicyTestMonitor returns a Monitor whose key type policy is set
// directly on its config; it is for testing validateKeys in isolation,
// without a key server.
func newPolicyTestMonitor(allowed, disallowed []string) *Monitor {
	var cfg config.Config
	cfg.KeyServer.AllowedSSHKeyTypes = allowed
	cfg.KeyServer.DisallowedSSHKeyTypes = disallowed
	return NewMonitor(&cfg, nil)
}

func TestValidateKeysDropsInvalidKeys(t *testing.T) {
	m := newPolicyTestMonitor(nil, nil)

	keys := []string{invalidPublicKey, validPublicKeyOne, rsaPublicKey}
	got := m.validateKeys(keys)
	if want := []string{validPublicKeyOne, rsaPublicKey}; !slices.Equal(got, want) {
		t.Fatalf("got keys %v, want %v", got, want)
	}
}

func TestValidateKeysAppliesKeyTypePolicy(t *testing.T) {
	tests := []struct {
		name       string
		allowed    []string
		disallowed []string
		want       []string
	}{
		{
			// Lists that are not set restrict nothing: every type
			// is allowed unless it is explicitly disallowed.
			name: "empty lists allow every type",
			want: []string{validPublicKeyOne, rsaPublicKey},
		},
		{
			name:    "asterisk allows every type",
			allowed: []string{"*"},
			want:    []string{validPublicKeyOne, rsaPublicKey},
		},
		{
			name:    "only listed types are allowed",
			allowed: []string{"ssh-ed25519"},
			want:    []string{validPublicKeyOne},
		},
		{
			name:       "disallowed wins over asterisk",
			allowed:    []string{"*"},
			disallowed: []string{"ssh-rsa"},
			want:       []string{validPublicKeyOne},
		},
		{
			name:       "disallowed wins over allowed",
			allowed:    []string{"ssh-ed25519", "ssh-rsa"},
			disallowed: []string{"ssh-rsa"},
			want:       []string{validPublicKeyOne},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newPolicyTestMonitor(tt.allowed, tt.disallowed)
			got := m.validateKeys([]string{validPublicKeyOne, rsaPublicKey})
			if !slices.Equal(got, tt.want) {
				t.Fatalf("got keys %v, want %v", got, tt.want)
			}
		})
	}
}

// The type policy comes from the yaml config: with only ssh-ed25519
// allowed, an rsa key fetched from the key server must not make it to
// the keys the update loop sees.
func TestPollKeyServerAppliesKeyTypePolicy(t *testing.T) {
	body := validPublicKeyOne + "\n" + rsaPublicKey + "\n"
	m, ch := newTestMonitorWithKeyServerYAML(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(body))
	}), 30, "    allowed_ssh_key_types:\n        - ssh-ed25519\n")

	m.pollKeyServer()

	if !notified(t, ch) {
		t.Fatal("expected a notification after the poll")
	}
	if got := m.GetKeys(); !slices.Equal(got, []string{validPublicKeyOne}) {
		t.Fatalf("got keys %v, want only the allowed ed25519 key", got)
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
	return newTestMonitorWithKeyServerYAML(t, handler, 30, "")
}

// newTestMonitorWithKeyServerYAML is newTestMonitor, with the key fetch
// timeout and any extra yaml lines inside the key_server section of
// the test config set by the caller, so tests can exercise the
// configured key type policy and fetch timeout end to end.
func newTestMonitorWithKeyServerYAML(t *testing.T, handler http.Handler, fetchTimeoutSeconds int, extraKeyServerYAML string) (*Monitor, <-chan struct{}) {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	cfg := loadTestConfig(t, server.URL, fetchTimeoutSeconds, extraKeyServerYAML)
	m := NewMonitor(&cfg, nil)
	return m, m.Subscribe()
}

// loadTestConfig writes a conf.yaml pointing the key server at
// keyServerURL with fetch_timeout_seconds: fetchTimeoutSeconds (plus
// any extra key_server yaml lines), makes its directory the working
// directory, and loads it through the config manager, exactly like the
// program does at startup: the values are proven to come out of a real
// config file rather than being constructed here.
func loadTestConfig(t *testing.T, keyServerURL string, fetchTimeoutSeconds int, extraKeyServerYAML string) config.Config {
	t.Helper()
	conf := "basic:\n    timer_interval_seconds: 60\nkey_server:\n    url: " + keyServerURL +
		"\n    fetch_timeout_seconds: " + strconv.Itoa(fetchTimeoutSeconds) + "\n" + extraKeyServerYAML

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
