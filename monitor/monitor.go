package monitor

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/jiawei2912/SimpleKeyDistribution/config"
	"github.com/jiawei2912/SimpleKeyDistribution/utils/mixins"
	"github.com/jiawei2912/SimpleKeyDistribution/utils/mylogger"
	"golang.org/x/crypto/ssh"
)

var logger = mylogger.GetLogger()

type Monitor struct {
	pausable mixins.Pausable
	notifier mixins.Notifier

	cfg *config.Config

	keysMu          sync.Mutex
	prevFetchedKeys []string
}

func NewMonitor(cfg *config.Config, prevFetchedKeys []string) *Monitor {
	return &Monitor{
		cfg:             cfg,
		prevFetchedKeys: slices.Clone(prevFetchedKeys),
	}
}

// Start starts the monitor in a separate goroutine
func (m *Monitor) Start() {
	m.PollOnce() // because the started coroutine calls the first time only after the timer
	go m.startMonitorCoroutine()
}

// PollOnce performs a single key server poll synchronously
// Leave this here JIC but the GoLang version doesn't support a
// one-shot mode anymore.
func (m *Monitor) PollOnce() {
	m.pollKeyServer()
}

func (m *Monitor) Stop() {
	m.pausable.Stop()
}

func (m *Monitor) Pause() {
	m.pausable.Pause()
}

func (m *Monitor) Resume() {
	m.pausable.Resume()
}

func (m *Monitor) Subscribe() <-chan struct{} {
	return m.notifier.Subscribe()
}

func (m *Monitor) GetKeys() []string {
	m.keysMu.Lock()
	defer m.keysMu.Unlock()

	keyCopy := make([]string, len(m.prevFetchedKeys))
	copy(keyCopy, m.prevFetchedKeys)
	return keyCopy
}

func (m *Monitor) startMonitorCoroutine() {
	timerDuration := time.Duration(m.cfg.Basic.TimerIntervalSeconds.Int()) * time.Second
	timer := time.NewTimer(timerDuration)
	for {
		if m.pausable.IsStopped() {
			return
		}
		m.pausable.WaitWhilePaused()
		select {
		case <-m.pausable.StateChangedSignal():
			// pausable state changed, restart the select
			continue
		case <-timer.C:
			timer.Reset(timerDuration)
			m.pollKeyServer()
		}
	}
}

// pollKeyServer fetches the current public keys from the key server. It
// expects a .txt file containing one public key per line.
func (m *Monitor) pollKeyServer() {
	keys, blankBody, err := m.fetchKeys()
	if err != nil {
		logger.Error("Failed to fetch keys from key server: %v", err)
		return
	}
	logger.Info("Fetched keys from key server.")

	keys = m.validateKeys(keys)

	// I'm not sorting the keys just incase it's somehow important. Maybe the user
	// likes to manually sort their keys, who knows?
	if slices.Equal(keys, m.prevFetchedKeys) {
		logger.Info("No changes in keys since last poll.")
		return
	}

	// Guard against erroneous replies (like a 404 page or a non-key file).
	// Wipe the keys locally iff we actually get a blank file.
	if len(keys) == 0 && !blankBody {
		logger.Warning("Key server returned a non-blank file with no valid keys. Is the key server or the key server url misconfigured? Keys have not been updated.")
		return
	}

	m.keysMu.Lock()
	m.prevFetchedKeys = keys
	m.keysMu.Unlock()
	m.notifier.Notify()
}

// fetchKeys downloads the key file from the configured key server.
// It returns a unique list of keys and reports whether the response
// body was blank — empty or whitespace only — i.e. the key server
// deliberately sent a blank key file.
func (m *Monitor) fetchKeys() (keys []string, blankBody bool, err error) {
	client := &http.Client{
		Timeout: time.Duration(m.cfg.KeyServer.FetchTimeoutSeconds.Int()) * time.Second,
	}
	resp, err := client.Get(m.cfg.KeyServer.URL.String())
	if err != nil {
		return nil, false, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 400 {
		return nil, false, fmt.Errorf("HTTP error occurred: %d %s", resp.StatusCode, http.StatusText(resp.StatusCode))
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, false, err
	}
	if !utf8.Valid(body) {
		return nil, false, errors.New("key server response is not valid UTF-8")
	}

	// A body of only whitespace counts as an intentionally blank file,
	// so stray blank lines never stand in the way of a deliberate wipe.
	blankBody = len(bytes.TrimSpace(body)) == 0

	// Deduplicate the keys with a map but preserve order with a list
	seen := make(map[string]struct{})
	keys = make([]string, 0)
	for _, line := range strings.Split(string(body), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			if _, ok := seen[line]; !ok {
				seen[line] = struct{}{}
				keys = append(keys, line)
			}
		}
	}
	return keys, blankBody, nil
}

func (m *Monitor) validateKeys(keys []string) []string {
	validated := make([]string, 0, len(keys))
	for _, key := range keys {
		pubKey, _, _, _, err := ssh.ParseAuthorizedKey([]byte(key))
		// Throw bad keys
		if err != nil {
			logger.Warning("Discarded invalid public key fetched from key server: %s", truncateForLog(key))
			continue
		}

		// Throw disallowed keys
		if slices.Contains(m.cfg.KeyServer.DisallowedSSHKeyTypes, pubKey.Type()) {
			logger.Info("Discarded disallowed public key of type %q: %s", pubKey.Type(), truncateForLog(key))
			continue
		}

		// Toss if key type isn't allowed
		// Empty list and * treated as allow all.
		allowedTypes := m.cfg.KeyServer.AllowedSSHKeyTypes
		if !(len(allowedTypes) == 0 || slices.Contains(allowedTypes, "*") || slices.Contains(allowedTypes, pubKey.Type())) {
			logger.Info("Discarded not allowed public key of type %q: %s", pubKey.Type(), truncateForLog(key))
			continue
		}

		validated = append(validated, key)
	}
	return validated
}

func truncateForLog(key string) string {
	const maxRunes = 32
	const suffixRunes = 4
	const prefixRunes = maxRunes - suffixRunes

	runes := []rune(key)
	if len(runes) <= maxRunes {
		return key
	}

	return string(runes[:prefixRunes]) + "..." + string(runes[len(runes)-suffixRunes:])
}
