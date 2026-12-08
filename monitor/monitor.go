package monitor

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/jiawei2912/SimpleKeyDistribution/config"
	"github.com/jiawei2912/SimpleKeyDistribution/utils/mixins"
	"github.com/jiawei2912/SimpleKeyDistribution/utils/mylogger"
)

var logger = mylogger.GetLogger()

type Monitor struct {
	pausable mixins.Pausable
	notifier mixins.Notifier

	cfg *config.Config

	keysMu          sync.Mutex
	prevFetchedKeys []string
}

func NewMonitor(cfg *config.Config) *Monitor {
	return &Monitor{cfg: cfg}
}

func (m *Monitor) Start() {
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
	keys, err := m.fetchKeys()
	if err != nil {
		logger.Error("Failed to fetch keys from key server: %v", err)
		return
	}
	logger.Info("Fetched keys from key server.")

	sshKeygen, err := exec.LookPath("ssh-keygen")
	if err == nil {
		logger.Info("ssh-keygen is present, validating keys.")
		keys = validateKeysWithSSHKeygen(keys, sshKeygen)
	} else {
		logger.Warning("Could not find ssh-keygen, skipping key validation.")
	}

	// I'm not sorting the keys just incase it's somehow important. Maybe the user
	// likes to manually sort their keys, who knows?
	if slices.Equal(keys, m.prevFetchedKeys) {
		logger.Info("No changes in keys since last poll.")
		return
	}

	m.keysMu.Lock()
	m.prevFetchedKeys = keys
	m.keysMu.Unlock()
	m.notifier.Notify()
}

// fetchKeys downloads the key file from the configured key server.
// It returns a unique list of keys.
func (m *Monitor) fetchKeys() ([]string, error) {
	resp, err := http.Get(m.cfg.KeyServer.URL.String())
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 400 {
		return nil, fmt.Errorf("HTTP error occurred: %d %s", resp.StatusCode, http.StatusText(resp.StatusCode))
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if !utf8.Valid(body) {
		return nil, errors.New("key server response is not valid UTF-8")
	}

	// Deduplicate the keys while keeping the order they appear in the
	// file. Map iteration order would be random, which would make two
	// identical fetches look like a change; sorting would impose an
	// order the user may have chosen deliberately.
	seen := make(map[string]struct{})
	keys := make([]string, 0)
	for _, line := range strings.Split(string(body), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			if _, ok := seen[line]; !ok {
				seen[line] = struct{}{}
				keys = append(keys, line)
			}
		}
	}
	return keys, nil
}

// validateKeysWithSSHKeygen validates each key with the ssh-keygen command
// assuming it's available at sshKeygen. Drops bad keys.
func validateKeysWithSSHKeygen(keys []string, sshKeygen string) []string {
	tmpFile, err := os.CreateTemp("", "skd-public-key-*.txt")
	if err != nil {
		logger.Warning("Could not create temporary file for key validation: %v", err)
		return keys
	}
	tmpPath := tmpFile.Name()
	tmpFile.Close()
	defer os.Remove(tmpPath)

	validated := make([]string, 0, len(keys))
	for _, key := range keys {
		if err := os.WriteFile(tmpPath, []byte(key+"\n"), 0o600); err != nil {
			logger.Warning("Could not write key for validation: %v", err)
			// Keep the key (soft-fail)
			validated = append(validated, key)
			continue
		}

		// ssh-keygen -l -f <file> to read key. It exits with a
		// non-zero if the key file can't be parsed by it.
		err := exec.Command(sshKeygen, "-l", "-f", tmpPath).Run()
		var exitErr *exec.ExitError
		switch {
		case err == nil:
			validated = append(validated, key)
		case errors.As(err, &exitErr):
			logger.Warning("Discarded invalid public key fetched from key server: %s", truncateForLog(key))
		default:
			logger.Warning("Could not run ssh-keygen to validate key: %v", err)
			validated = append(validated, key)
		}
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
