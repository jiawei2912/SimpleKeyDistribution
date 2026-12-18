package config

import (
	"os"
	"strings"
	"testing"

	"github.com/jiawei2912/SimpleKeyDistribution/constants"
	"gopkg.in/yaml.v3"
)

// validConfYAML is a config with every section populated, used by the
// load and lifecycle tests.
const validConfYAML = `basic:
    timer_interval_seconds: 60
    override_existing_keys: false
    check_perms: true
    fix_perms: true
    authorised_keys_path: .ssh/authorized_keys
key_server:
    url: https://keys.example.com/authorized_keys.txt
    fetch_timeout_seconds: 45
    allowed_ssh_key_types:
        - ssh-ed25519
        - ssh-rsa
    disallowed_ssh_key_types:
        - ssh-dss
webhook:
    enabled: true
    host_name: test-host
    url: https://hooks.example.com/skd
`

// newTestManager returns a fresh Manager, independent of the singleton,
// so tests cannot disturb each other through shared state.
func newTestManager() *Manager {
	return &Manager{config: &Config{}}
}

// writeConf writes content to the config file in the current working
// directory.
func writeConf(t *testing.T, content string) {
	t.Helper()
	if err := os.WriteFile(constants.ConfigPath, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestLoadConfigCreatesDefaultFile(t *testing.T) {
	chdir(t, t.TempDir())

	cfg, created, err := loadConfig(constants.ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	if !created {
		t.Fatal("expected created=true when no config file exists")
	}

	// The default file must have been written to disk...
	info, err := os.Stat(constants.ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o644 {
		t.Errorf("default config permissions = %o, want 644", info.Mode().Perm())
	}
	// ...and be loadable again.
	if _, created, err := loadConfig(constants.ConfigPath); err != nil || created {
		t.Fatalf("re-loading the default file: created=%v err=%v", created, err)
	}

	// Default values.
	if cfg.Basic.TimerIntervalSeconds.Int() != 300 {
		t.Errorf("default timer_interval_seconds = %d, want 300", cfg.Basic.TimerIntervalSeconds.Int())
	}
	if !cfg.Basic.OverrideExistingKeys {
		t.Error("default override_existing_keys = false, want true")
	}
	if !cfg.Basic.CheckPerms {
		t.Error("default check_perms = false, want true")
	}
	if !cfg.Basic.FixPerms {
		t.Error("default fix_perms = false, want true")
	}
	if got := cfg.Basic.AuthorisedKeysPath.String(); got != ".ssh/authorized_keys" {
		t.Errorf("default authorised_keys_path = %q, want .ssh/authorized_keys", got)
	}
	if got := cfg.KeyServer.URL.String(); got != "" {
		t.Errorf("default key_server.url = %q, want empty", got)
	}
	if cfg.KeyServer.FetchTimeoutSeconds.Int() != 30 {
		t.Errorf("default fetch_timeout_seconds = %d, want 30", cfg.KeyServer.FetchTimeoutSeconds.Int())
	}
	if got := cfg.KeyServer.AllowedSSHKeyTypes; len(got) != len(constants.DefaultAllowedSSHKeyTypes) {
		t.Errorf("default allowed_ssh_key_types = %v, want the default list", got)
	}
	if got := cfg.KeyServer.DisallowedSSHKeyTypes; len(got) != len(constants.DefaultDisallowedSSHKeyTypes) {
		t.Errorf("default disallowed_ssh_key_types = %v, want the default list", got)
	}
	if cfg.Webhook.Enabled {
		t.Error("default webhook.enabled = true, want false")
	}
}

func TestLoadConfigReadsExistingFile(t *testing.T) {
	chdir(t, t.TempDir())
	writeConf(t, validConfYAML)

	cfg, created, err := loadConfig(constants.ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	if created {
		t.Fatal("expected created=false for an existing config file")
	}

	if cfg.Basic.TimerIntervalSeconds.Int() != 60 {
		t.Errorf("timer_interval_seconds = %d, want 60", cfg.Basic.TimerIntervalSeconds.Int())
	}
	if cfg.Basic.OverrideExistingKeys {
		t.Error("override_existing_keys = true, want false")
	}
	if !cfg.Basic.CheckPerms {
		t.Error("check_perms = false, want true")
	}
	if !cfg.Basic.FixPerms {
		t.Error("fix_perms = false, want true")
	}
	if got := cfg.Basic.AuthorisedKeysPath.String(); got != ".ssh/authorized_keys" {
		t.Errorf("authorised_keys_path = %q, want .ssh/authorized_keys", got)
	}
	if got := cfg.KeyServer.URL.String(); got != "https://keys.example.com/authorized_keys.txt" {
		t.Errorf("key_server.url = %q", got)
	}
	if cfg.KeyServer.FetchTimeoutSeconds.Int() != 45 {
		t.Errorf("fetch_timeout_seconds = %d, want 45", cfg.KeyServer.FetchTimeoutSeconds.Int())
	}
	if got := cfg.KeyServer.AllowedSSHKeyTypes; len(got) != 2 || got[0] != "ssh-ed25519" || got[1] != "ssh-rsa" {
		t.Errorf("allowed_ssh_key_types = %v", got)
	}
	if got := cfg.KeyServer.DisallowedSSHKeyTypes; len(got) != 1 || got[0] != "ssh-dss" {
		t.Errorf("disallowed_ssh_key_types = %v", got)
	}
	if !cfg.Webhook.Enabled {
		t.Error("webhook.enabled = false, want true")
	}
	if cfg.Webhook.HostName != "test-host" {
		t.Errorf("webhook.host_name = %q", cfg.Webhook.HostName)
	}
	if got := cfg.Webhook.WebhookURL.String(); got != "https://hooks.example.com/skd" {
		t.Errorf("webhook.url = %q", got)
	}
}

func TestLoadConfigInvalidYAML(t *testing.T) {
	chdir(t, t.TempDir())
	writeConf(t, "basic: [this is not a config")

	if _, _, err := loadConfig(constants.ConfigPath); err == nil {
		t.Fatal("expected an error for malformed YAML")
	}
}

func TestLoadConfigRejectsInvalidInterval(t *testing.T) {
	tests := []struct {
		name  string
		value string
	}{
		{name: "negative", value: "-5"},
		{name: "zero", value: "0"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			chdir(t, t.TempDir())
			writeConf(t, "basic:\n    timer_interval_seconds: "+tt.value+"\n")

			_, _, err := loadConfig(constants.ConfigPath)
			if err == nil {
				t.Fatal("expected an error for a non-positive timer_interval_seconds")
			}
			if !strings.Contains(err.Error(), "value must be positive") {
				t.Fatalf("got %q, want a positive value error", err)
			}
		})
	}
}

func TestLoadConfigRejectsInvalidFetchTimeout(t *testing.T) {
	tests := []struct {
		name  string
		value string
	}{
		{name: "negative", value: "-5"},
		{name: "zero", value: "0"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			chdir(t, t.TempDir())
			writeConf(t, "key_server:\n    url: https://keys.example.com/keys.txt\n    fetch_timeout_seconds: "+tt.value+"\n")

			_, _, err := loadConfig(constants.ConfigPath)
			if err == nil {
				t.Fatal("expected an error for a non-positive fetch_timeout_seconds")
			}
			if !strings.Contains(err.Error(), "value must be positive") {
				t.Fatalf("got %q, want a positive value error", err)
			}
		})
	}
}

func TestLoadConfigRejectsURLWithoutScheme(t *testing.T) {
	chdir(t, t.TempDir())
	writeConf(t, "key_server:\n    url: keys.example.com/authorized_keys.txt\n")

	_, _, err := loadConfig(constants.ConfigPath)
	if err == nil {
		t.Fatal("expected an error for a key server URL without a scheme")
	}
	if !strings.Contains(err.Error(), "missing scheme") {
		t.Fatalf("got %q, want a missing scheme error", err)
	}
}

func TestValidateYamlConfig(t *testing.T) {
	tests := []struct {
		name    string
		conf    string
		wantErr string // empty means the config must validate
	}{
		{
			name:    "empty key server URL",
			conf:    "basic:\n    timer_interval_seconds: 60\n",
			wantErr: "key server URL cannot be empty",
		},
		{
			name:    "http key server URL",
			conf:    "basic:\n    timer_interval_seconds: 60\nkey_server:\n    url: http://keys.example.com/keys.txt\n",
			wantErr: "must use https",
		},
		{
			name: "https key server URL",
			conf: "basic:\n    timer_interval_seconds: 60\nkey_server:\n    url: https://keys.example.com/keys.txt\n    fetch_timeout_seconds: 30\n",
		},
		{
			name: "http key server URL for localhost",
			conf: "basic:\n    timer_interval_seconds: 60\nkey_server:\n    url: http://127.0.0.1:8080/keys.txt\n    fetch_timeout_seconds: 30\n",
		},
		{
			name:    "webhook enabled without URL",
			conf:    "basic:\n    timer_interval_seconds: 60\nkey_server:\n    url: https://keys.example.com/keys.txt\n    fetch_timeout_seconds: 30\nwebhook:\n    enabled: true\n",
			wantErr: "webhook URL cannot be empty",
		},
		{
			name: "webhook enabled with URL",
			conf: "basic:\n    timer_interval_seconds: 60\nkey_server:\n    url: https://keys.example.com/keys.txt\n    fetch_timeout_seconds: 30\nwebhook:\n    enabled: true\n    url: https://hooks.example.com/skd\n",
		},
		{
			// fix_perms only makes sense when check_perms is on:
			// there is nothing to fix if nothing is checked.
			name:    "fix_perms without check_perms",
			conf:    "basic:\n    timer_interval_seconds: 60\n    fix_perms: true\nkey_server:\n    url: https://keys.example.com/keys.txt\n    fetch_timeout_seconds: 30\n",
			wantErr: "fix_perms cannot be true if check_perms is false",
		},
		{
			name: "fix_perms with check_perms",
			conf: "basic:\n    timer_interval_seconds: 60\n    check_perms: true\n    fix_perms: true\nkey_server:\n    url: https://keys.example.com/keys.txt\n    fetch_timeout_seconds: 30\n",
		},
		{
			// A missing interval unmarshals to 0; PositiveInt never
			// fires, so validation must catch it instead.
			name:    "missing timer interval",
			conf:    "key_server:\n    url: https://keys.example.com/keys.txt\n",
			wantErr: "timer interval must be positive",
		},
		{
			name: "timer interval present",
			conf: "basic:\n    timer_interval_seconds: 300\nkey_server:\n    url: https://keys.example.com/keys.txt\n    fetch_timeout_seconds: 30\n",
		},
		{
			// Like the timer interval, a missing fetch timeout
			// unmarshals to 0 (PositiveInt never fires on a key that
			// isn't there) and must be caught by validation instead.
			name:    "missing fetch timeout",
			conf:    "basic:\n    timer_interval_seconds: 60\nkey_server:\n    url: https://keys.example.com/keys.txt\n",
			wantErr: "fetch timeout must be positive",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var cfg yamlConfig
			if err := yaml.Unmarshal([]byte(tt.conf), &cfg); err != nil {
				t.Fatalf("failed to unmarshal test config: %v", err)
			}

			err := ValidateYamlConfig(cfg)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("got %v, want an error containing %q", err, tt.wantErr)
			}
		})
	}
}

func TestGetManagerSingleton(t *testing.T) {
	if GetManager() != GetManager() {
		t.Fatal("GetManager must return the same instance every time")
	}
}

func TestManagerGetConfigLoadsAndCaches(t *testing.T) {
	chdir(t, t.TempDir())
	writeConf(t, validConfYAML)

	m := newTestManager()
	if m.IsInitialised() {
		t.Fatal("a fresh manager must not be initialised")
	}

	cfg, created, err := m.GetConfig()
	if err != nil {
		t.Fatal(err)
	}
	if created {
		t.Fatal("expected created=false for an existing config file")
	}
	if got := cfg.KeyServer.URL.String(); got != "https://keys.example.com/authorized_keys.txt" {
		t.Errorf("key_server.url = %q", got)
	}
	if !m.IsInitialised() {
		t.Error("manager should be initialised after a successful load")
	}

	// A second call must return the cached config, not re-read the file.
	writeConf(t, "basic:\n    timer_interval_seconds: 300\nkey_server:\n    url: https://elsewhere.example.com/keys.txt\n    fetch_timeout_seconds: 30\n")
	cfg, _, err = m.GetConfig()
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.KeyServer.URL.String(); got != "https://keys.example.com/authorized_keys.txt" {
		t.Errorf("key_server.url = %q, want the cached value", got)
	}
}

func TestManagerGetConfigCreatesDefault(t *testing.T) {
	chdir(t, t.TempDir())

	m := newTestManager()
	cfg, created, err := m.GetConfig()
	if err != nil {
		t.Fatal(err)
	}
	if !created {
		t.Fatal("expected created=true when no config file exists")
	}
	if cfg.Basic.TimerIntervalSeconds.Int() != 300 {
		t.Errorf("timer_interval_seconds = %d, want the default 300", cfg.Basic.TimerIntervalSeconds.Int())
	}
	if m.IsInitialised() {
		t.Error("the manager is not initialised after creating a default; the caller is expected to fill the file in")
	}

	// Until the user sets a key server URL, the next call fails
	// validation instead of running with an unusable config.
	if _, _, err := m.GetConfig(); err == nil || !strings.Contains(err.Error(), "key server URL cannot be empty") {
		t.Fatalf("got %v, want a key server URL validation error", err)
	}
}

func TestManagerGetConfigInvalidFile(t *testing.T) {
	chdir(t, t.TempDir())
	writeConf(t, "basic:\n    timer_interval_seconds: 60\nwebhook:\n    enabled: true\n") // key server URL missing

	m := newTestManager()
	_, created, err := m.GetConfig()
	if err == nil || !strings.Contains(err.Error(), "key server URL cannot be empty") {
		t.Fatalf("got %v, want a key server URL validation error", err)
	}
	if created {
		t.Error("expected created=false for an existing (invalid) file")
	}
	if m.IsInitialised() {
		t.Error("the manager must not be initialised after a failed load")
	}
}

// With no config file, GetSavedConfigOrDefaults hands out the defaults
// without creating the file — unlike loadConfig and GetConfig, which
// write the default file as a side effect. A caller that goes on to
// fail (configure with a bad setting, say) must not leave a file
// behind.
func TestManagerGetSavedConfigOrDefaultsWithoutFile(t *testing.T) {
	chdir(t, t.TempDir())

	m := newTestManager()
	cfg, err := m.GetSavedConfigOrDefaults()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Basic.TimerIntervalSeconds.Int() != 300 {
		t.Errorf("timer_interval_seconds = %d, want the default 300", cfg.Basic.TimerIntervalSeconds.Int())
	}
	if cfg.KeyServer.FetchTimeoutSeconds.Int() != 30 {
		t.Errorf("fetch_timeout_seconds = %d, want the default 30", cfg.KeyServer.FetchTimeoutSeconds.Int())
	}
	if _, err := os.Stat(constants.ConfigPath); !os.IsNotExist(err) {
		t.Fatal("GetSavedConfigOrDefaults must not create the config file")
	}
}

// A saved config that does not validate is still returned, unlike
// from GetSavedConfig: this leniency is what lets configure repair an
// invalid file — only the config built on top of this one has to
// validate.
func TestManagerGetSavedConfigOrDefaultsLoadsLeniently(t *testing.T) {
	chdir(t, t.TempDir())
	// The http key server URL is refused by validation (MITM
	// protection), so this file is valid yaml but an invalid config.
	writeConf(t, "basic:\n    timer_interval_seconds: 60\nkey_server:\n    url: http://keys.example.com/keys.txt\n    fetch_timeout_seconds: 30\n")

	m := newTestManager()
	if _, err := m.GetSavedConfig(); err == nil {
		t.Fatal("GetSavedConfig must refuse a config that does not validate")
	}
	cfg, err := m.GetSavedConfigOrDefaults()
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.KeyServer.URL.String(); got != "http://keys.example.com/keys.txt" {
		t.Errorf("key_server.url = %q, want the file's value as-is", got)
	}
}

// A file that is not valid yaml at all is an error, not a config.
func TestManagerGetSavedConfigOrDefaultsMalformedFile(t *testing.T) {
	chdir(t, t.TempDir())
	writeConf(t, "basic: [this is not a config")

	m := newTestManager()
	if _, err := m.GetSavedConfigOrDefaults(); err == nil {
		t.Fatal("GetSavedConfigOrDefaults must fail on a malformed config file")
	}
}

func TestManagerReload(t *testing.T) {
	chdir(t, t.TempDir())
	writeConf(t, validConfYAML)

	m := newTestManager()
	if err := m.Reload(); err != nil {
		t.Fatal(err)
	}
	cfg, _, err := m.GetConfig()
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.Webhook.HostName; got != "test-host" {
		t.Fatalf("webhook.host_name = %q, want test-host", got)
	}

	// A reload picks up changes made to the file.
	writeConf(t, "basic:\n    timer_interval_seconds: 300\nkey_server:\n    url: https://elsewhere.example.com/keys.txt\n    fetch_timeout_seconds: 30\n")
	if err := m.Reload(); err != nil {
		t.Fatal(err)
	}
	cfg, _, err = m.GetConfig()
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.KeyServer.URL.String(); got != "https://elsewhere.example.com/keys.txt" {
		t.Fatalf("key_server.url = %q after reload", got)
	}

	// A failed reload keeps the running config.
	writeConf(t, "basic: [not a config")
	if err := m.Reload(); err == nil {
		t.Fatal("expected an error for a malformed config file")
	}
	cfg, _, err = m.GetConfig()
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.KeyServer.URL.String(); got != "https://elsewhere.example.com/keys.txt" {
		t.Fatalf("key_server.url = %q after a failed reload, want the previous value", got)
	}
}

func TestManagerReloadWith(t *testing.T) {
	chdir(t, t.TempDir())

	var yamlCfg yamlConfig
	yamlCfg.Basic.TimerIntervalSeconds = 60
	yamlCfg.KeyServer.URL = "https://keys.example.com/keys.txt"
	yamlCfg.KeyServer.FetchTimeoutSeconds = 30

	m := newTestManager()
	if err := m.ReloadWith(Config{yamlConfig: yamlCfg}); err != nil {
		t.Fatal(err)
	}
	cfg, _, err := m.GetConfig()
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.KeyServer.URL.String(); got != "https://keys.example.com/keys.txt" {
		t.Errorf("key_server.url = %q", got)
	}

	// An invalid config must be rejected.
	yamlCfg.KeyServer.URL = ""
	if err := m.ReloadWith(Config{yamlConfig: yamlCfg}); err == nil {
		t.Fatal("expected an error for a config without a key server URL")
	}
}

func TestManagerSaveRunningConfig(t *testing.T) {
	chdir(t, t.TempDir())
	// A file that already exists gets backed up as .bak before saving.
	writeConf(t, "old content\n")

	var yamlCfg yamlConfig
	yamlCfg.Basic.TimerIntervalSeconds = 60
	yamlCfg.KeyServer.URL = "https://keys.example.com/keys.txt"
	yamlCfg.KeyServer.FetchTimeoutSeconds = 30
	m := newTestManager()
	if err := m.ReloadWith(Config{yamlConfig: yamlCfg}); err != nil {
		t.Fatal(err)
	}

	if err := m.SaveRunningConfig(); err != nil {
		t.Fatal(err)
	}

	bak, err := os.ReadFile(constants.ConfigPath + ".bak")
	if err != nil {
		t.Fatal(err)
	}
	if string(bak) != "old content\n" {
		t.Errorf(".bak content = %q, want the previous file", string(bak))
	}

	saved, err := m.GetSavedConfig()
	if err != nil {
		t.Fatal(err)
	}
	if got := saved.KeyServer.URL.String(); got != "https://keys.example.com/keys.txt" {
		t.Errorf("saved key_server.url = %q", got)
	}
}

func TestManagerSaveConfig(t *testing.T) {
	chdir(t, t.TempDir())

	var yamlCfg yamlConfig
	yamlCfg.Basic.TimerIntervalSeconds = 300
	yamlCfg.KeyServer.URL = "https://keys.example.com/keys.txt"
	yamlCfg.KeyServer.FetchTimeoutSeconds = 30

	m := newTestManager()
	if err := m.SaveConfig(Config{yamlConfig: yamlCfg}); err != nil {
		t.Fatal(err)
	}

	loaded, created, err := loadConfig(constants.ConfigPath)
	if err != nil || created {
		t.Fatalf("re-loading the saved file: created=%v err=%v", created, err)
	}
	if got := loaded.KeyServer.URL.String(); got != "https://keys.example.com/keys.txt" {
		t.Errorf("saved key_server.url = %q", got)
	}
	if loaded.Basic.TimerIntervalSeconds.Int() != 300 {
		t.Errorf("saved timer_interval_seconds = %d, want 300", loaded.Basic.TimerIntervalSeconds.Int())
	}

	// An invalid config is not written to disk.
	yamlCfg.KeyServer.URL = ""
	if err := m.SaveConfig(Config{yamlConfig: yamlCfg}); err == nil {
		t.Fatal("expected an error for a config without a key server URL")
	}
	loaded, _, err = loadConfig(constants.ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := loaded.KeyServer.URL.String(); got != "https://keys.example.com/keys.txt" {
		t.Errorf("key_server.url = %q after a failed save, want the previous value", got)
	}
}

func TestConfigMarshalYAML(t *testing.T) {
	var yamlCfg yamlConfig
	yamlCfg.Basic.TimerIntervalSeconds = 60
	yamlCfg.KeyServer.URL = "https://keys.example.com/keys.txt"
	yamlCfg.KeyServer.FetchTimeoutSeconds = 30
	yamlCfg.Webhook.HostName = "test-host"

	data, err := yaml.Marshal(Config{yamlConfig: yamlCfg})
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, want := range []string{
		"basic:",
		"timer_interval_seconds: 60",
		"key_server:",
		"url: https://keys.example.com/keys.txt",
		"fetch_timeout_seconds: 30",
		"webhook:",
		"host_name: test-host",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("marshalled config %q is missing %q", text, want)
		}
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
