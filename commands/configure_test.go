package commands

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/jiawei2912/SimpleKeyDistribution/config"
	"github.com/jiawei2912/SimpleKeyDistribution/constants"
)

// validConfYAML is a config with every section populated, used by the
// configure flow tests.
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

// writeConf writes content to the config file in the current working
// directory.
func writeConf(t *testing.T, content string) {
	t.Helper()
	if err := os.WriteFile(constants.ConfigPath, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// The registry is what makes the flag exist; a command that is
// written but never registered is silently unreachable from the CLI.
func TestConfigureCmdIsRegistered(t *testing.T) {
	for _, cmd := range RegisteredCLICommands {
		if cmd.Name() != "configure" {
			continue
		}
		// The router registers the flag based on the default value's
		// type; --configure is a presence flag, so it must be a bool.
		if _, ok := cmd.DefaultValue().(bool); !ok {
			t.Fatalf("the configure flag's default value is %T, want bool", cmd.DefaultValue())
		}
		return
	}
	t.Fatal("ConfigureCmd must be registered in RegisteredCLICommands, or the --configure flag will not exist")
}

// Configure is all or nothing: a bad setting anywhere in the list
// aborts before the file is written, even when earlier settings were
// fine — so nothing is half-configured.
func TestConfigureCmdExecuteWritesNothingOnBadSetting(t *testing.T) {
	chdir(t, t.TempDir())

	err := (ConfigureCmd{}).Execute([]string{
		"key_server.url=https://keys.example.com/keys.txt",
		"basic.nope=true",
	})
	if err == nil || !strings.Contains(err.Error(), "unknown setting") {
		t.Fatalf("got %v, want an unknown setting error", err)
	}

	if _, err := os.Stat(constants.ConfigPath); !os.IsNotExist(err) {
		t.Fatal("a failed configure must not create the config file")
	}
}

// --configure without settings is a no-op, not an empty configure.
func TestConfigureCmdExecuteWithoutSettings(t *testing.T) {
	chdir(t, t.TempDir())

	if err := (ConfigureCmd{}).Execute(nil); err == nil || !strings.Contains(err.Error(), "no settings given") {
		t.Fatalf("got %v, want a no settings error", err)
	}
}

func TestParseSetting(t *testing.T) {
	tests := []struct {
		name    string
		setting string
		wantKey string
		wantVal string
		wantErr string // empty means the setting must parse
	}{
		{name: "key and value", setting: "basic.check_perms=false", wantKey: "basic.check_perms", wantVal: "false"},
		{name: "empty value", setting: "key_server.allowed_ssh_key_types=", wantKey: "key_server.allowed_ssh_key_types", wantVal: ""},
		// The value may itself contain '=' (a URL with a query); the
		// setting splits at the first '=' only.
		{name: "value with equals", setting: "key_server.url=https://example.com/keys?a=b", wantKey: "key_server.url", wantVal: "https://example.com/keys?a=b"},
		{name: "spaces around key and value", setting: " basic.check_perms = false ", wantKey: "basic.check_perms", wantVal: "false"},
		{name: "missing value", setting: "basic.check_perms", wantErr: "expected section.key=value"},
		{name: "empty key", setting: "=false", wantErr: "expected section.key=value"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			key, value, err := parseSetting(tt.setting)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("got %v, want an error containing %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if key != tt.wantKey || value != tt.wantVal {
				t.Fatalf("parseSetting(%q) = (%q, %q), want (%q, %q)", tt.setting, key, value, tt.wantKey, tt.wantVal)
			}
		})
	}
}

// Every known key must reach its field; the keys mirror the yaml keys
// so a setting works exactly where the same line would in conf.yaml.
func TestApplySettingSetsEachField(t *testing.T) {
	tests := []struct {
		name    string
		setting string
		verify  func(t *testing.T, cfg *config.Config)
	}{
		{
			name:    "timer interval",
			setting: "basic.timer_interval_seconds=45",
			verify: func(t *testing.T, cfg *config.Config) {
				if cfg.Basic.TimerIntervalSeconds.Int() != 45 {
					t.Errorf("timer_interval_seconds = %d, want 45", cfg.Basic.TimerIntervalSeconds.Int())
				}
			},
		},
		{
			name:    "override existing keys",
			setting: "basic.override_existing_keys=false",
			verify: func(t *testing.T, cfg *config.Config) {
				if cfg.Basic.OverrideExistingKeys {
					t.Error("override_existing_keys = true, want false")
				}
			},
		},
		{
			name:    "check perms",
			setting: "basic.check_perms=false",
			verify: func(t *testing.T, cfg *config.Config) {
				if cfg.Basic.CheckPerms {
					t.Error("check_perms = true, want false")
				}
			},
		},
		{
			name:    "fix perms",
			setting: "basic.fix_perms=false",
			verify: func(t *testing.T, cfg *config.Config) {
				if cfg.Basic.FixPerms {
					t.Error("fix_perms = true, want false")
				}
			},
		},
		{
			name:    "ensure live keys",
			setting: "basic.ensure_live_keys=false",
			verify: func(t *testing.T, cfg *config.Config) {
				if cfg.Basic.EnsureLiveKeys {
					t.Error("ensure_live_keys = true, want false")
				}
			},
		},
		{
			name:    "authorised keys path",
			setting: "basic.authorised_keys_path=/etc/ssh/authorized_keys",
			verify: func(t *testing.T, cfg *config.Config) {
				if got := cfg.Basic.AuthorisedKeysPath.String(); got != "/etc/ssh/authorized_keys" {
					t.Errorf("authorised_keys_path = %q", got)
				}
			},
		},
		{
			name:    "key server url",
			setting: "key_server.url=https://keys.example.com/keys.txt",
			verify: func(t *testing.T, cfg *config.Config) {
				if got := cfg.KeyServer.URL.String(); got != "https://keys.example.com/keys.txt" {
					t.Errorf("key_server.url = %q", got)
				}
			},
		},
		{
			name:    "fetch timeout",
			setting: "key_server.fetch_timeout_seconds=60",
			verify: func(t *testing.T, cfg *config.Config) {
				if cfg.KeyServer.FetchTimeoutSeconds.Int() != 60 {
					t.Errorf("fetch_timeout_seconds = %d, want 60", cfg.KeyServer.FetchTimeoutSeconds.Int())
				}
			},
		},
		{
			name:    "allowed key types",
			setting: "key_server.allowed_ssh_key_types=ssh-ed25519,ssh-rsa",
			verify: func(t *testing.T, cfg *config.Config) {
				if want := []string{"ssh-ed25519", "ssh-rsa"}; !slices.Equal(cfg.KeyServer.AllowedSSHKeyTypes, want) {
					t.Errorf("allowed_ssh_key_types = %v, want %v", cfg.KeyServer.AllowedSSHKeyTypes, want)
				}
			},
		},
		{
			name:    "disallowed key types",
			setting: "key_server.disallowed_ssh_key_types=ssh-dss",
			verify: func(t *testing.T, cfg *config.Config) {
				if want := []string{"ssh-dss"}; !slices.Equal(cfg.KeyServer.DisallowedSSHKeyTypes, want) {
					t.Errorf("disallowed_ssh_key_types = %v, want %v", cfg.KeyServer.DisallowedSSHKeyTypes, want)
				}
			},
		},
		{
			name:    "webhook enabled",
			setting: "webhook.enabled=true",
			verify: func(t *testing.T, cfg *config.Config) {
				if !cfg.Webhook.Enabled {
					t.Error("webhook.enabled = false, want true")
				}
			},
		},
		{
			name:    "webhook host name",
			setting: "webhook.host_name=other-host",
			verify: func(t *testing.T, cfg *config.Config) {
				if cfg.Webhook.HostName != "other-host" {
					t.Errorf("webhook.host_name = %q", cfg.Webhook.HostName)
				}
			},
		},
		{
			name:    "webhook url",
			setting: "webhook.url=https://hooks.example.com/skd",
			verify: func(t *testing.T, cfg *config.Config) {
				if got := cfg.Webhook.WebhookURL.String(); got != "https://hooks.example.com/skd" {
					t.Errorf("webhook.url = %q", got)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			key, value, err := parseSetting(tt.setting)
			if err != nil {
				t.Fatal(err)
			}
			var cfg config.Config
			if err := setSetting(&cfg, key, value); err != nil {
				t.Fatal(err)
			}
			tt.verify(t, &cfg)
		})
	}
}

// Values that would not survive the config file's own rules are
// rejected at the setting itself: the typed settings are parsed
// through the config types' own yaml unmarshalling, so the command
// line cannot accept anything the file would refuse — and the
// rejection carries the config type's error, with the setting named.
func TestApplySettingRejectsBadValues(t *testing.T) {
	tests := []struct {
		name    string
		setting string
		wantErr string
	}{
		{name: "bad bool", setting: "basic.check_perms=maybe", wantErr: "value must be true or false"},
		{name: "zero int", setting: "basic.timer_interval_seconds=0", wantErr: "value must be positive"},
		{name: "negative int", setting: "key_server.fetch_timeout_seconds=-1", wantErr: "value must be positive"},
		{name: "non-int", setting: "basic.timer_interval_seconds=1.5", wantErr: "invalid positive integer 1.5"},
		{name: "key server url without scheme", setting: "key_server.url=keys.example.com/keys.txt", wantErr: "missing scheme"},
		{name: "webhook url without scheme", setting: "webhook.url=hooks.example.com/skd", wantErr: "missing scheme"},
		{name: "bad path character", setting: "basic.authorised_keys_path=a<b", wantErr: "contains illegal path character"},
		{name: "unknown key", setting: "basic.nope=true", wantErr: "unknown setting"},
		{name: "unknown section", setting: "nope.url=true", wantErr: "unknown setting"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			key, value, err := parseSetting(tt.setting)
			if err != nil {
				t.Fatal(err)
			}
			var cfg config.Config
			err = setSetting(&cfg, key, value)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("got %v, want an error containing %q", err, tt.wantErr)
			}
		})
	}
}

func TestApplySettingParsesLists(t *testing.T) {
	var cfg config.Config

	// Entries are split on commas and trimmed, so shell-friendly
	// spacing does not corrupt the values.
	err := setSetting(&cfg, "key_server.allowed_ssh_key_types", " ssh-ed25519 , ssh-rsa ,")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"ssh-ed25519", "ssh-rsa"}; !slices.Equal(cfg.KeyServer.AllowedSSHKeyTypes, want) {
		t.Fatalf("allowed_ssh_key_types = %v, want %v", cfg.KeyServer.AllowedSSHKeyTypes, want)
	}

	// An empty value clears the list: for the allowed types that
	// means every type is allowed again.
	if err := setSetting(&cfg, "key_server.allowed_ssh_key_types", ""); err != nil {
		t.Fatal(err)
	}
	if len(cfg.KeyServer.AllowedSSHKeyTypes) != 0 {
		t.Fatalf("allowed_ssh_key_types = %v, want empty", cfg.KeyServer.AllowedSSHKeyTypes)
	}
}

// With no config file yet, configure builds a valid one from the
// defaults plus the given settings — the fastest path from a fresh
// clone to a working SKD.
func TestConfigureCreatesConfigFileFromDefaults(t *testing.T) {
	chdir(t, t.TempDir())

	err := (ConfigureCmd{}).Execute([]string{
		"key_server.url=https://keys.example.com/keys.txt",
		"basic.timer_interval_seconds=60",
	})
	if err != nil {
		t.Fatal(err)
	}

	// The configured config is the manager's running config...
	running, _, err := config.GetManager().GetConfig()
	if err != nil {
		t.Fatal(err)
	}
	if got := running.KeyServer.URL.String(); got != "https://keys.example.com/keys.txt" {
		t.Errorf("key_server.url = %q", got)
	}
	if running.Basic.TimerIntervalSeconds.Int() != 60 {
		t.Errorf("timer_interval_seconds = %d, want 60", running.Basic.TimerIntervalSeconds.Int())
	}

	// ...and it was saved to disk, where the untouched settings keep
	// their defaults. GetSavedConfig validates as well, so this also
	// proves the configured file is one SKD would start with.
	saved, err := config.GetManager().GetSavedConfig()
	if err != nil {
		t.Fatal(err)
	}
	if got := saved.KeyServer.URL.String(); got != "https://keys.example.com/keys.txt" {
		t.Errorf("saved key_server.url = %q", got)
	}
	if saved.Basic.TimerIntervalSeconds.Int() != 60 {
		t.Errorf("saved timer_interval_seconds = %d, want 60", saved.Basic.TimerIntervalSeconds.Int())
	}
	if saved.KeyServer.FetchTimeoutSeconds.Int() != 30 {
		t.Errorf("fetch_timeout_seconds = %d, want the default 30", saved.KeyServer.FetchTimeoutSeconds.Int())
	}
	if !saved.Basic.CheckPerms {
		t.Error("check_perms = false, want the default true")
	}
	if saved.Webhook.Enabled {
		t.Error("webhook.enabled = true, want the default false")
	}
}

// Configuring updates only the named settings; everything else in
// the file is preserved.
func TestConfigureUpdatesExistingFile(t *testing.T) {
	chdir(t, t.TempDir())
	writeConf(t, validConfYAML)

	if err := (ConfigureCmd{}).Execute([]string{
		"basic.timer_interval_seconds=120",
		"webhook.host_name=other-host",
	}); err != nil {
		t.Fatal(err)
	}

	saved, err := config.GetManager().GetSavedConfig()
	if err != nil {
		t.Fatal(err)
	}
	if saved.Basic.TimerIntervalSeconds.Int() != 120 {
		t.Errorf("timer_interval_seconds = %d, want 120", saved.Basic.TimerIntervalSeconds.Int())
	}
	if saved.Webhook.HostName != "other-host" {
		t.Errorf("webhook.host_name = %q, want other-host", saved.Webhook.HostName)
	}
	// The settings that were not named are untouched.
	if !saved.Basic.CheckPerms {
		t.Error("check_perms = false, want the original true")
	}
	if got := saved.KeyServer.URL.String(); got != "https://keys.example.com/authorized_keys.txt" {
		t.Errorf("key_server.url = %q, want the original value", got)
	}
	if saved.KeyServer.FetchTimeoutSeconds.Int() != 45 {
		t.Errorf("fetch_timeout_seconds = %d, want the original 45", saved.KeyServer.FetchTimeoutSeconds.Int())
	}
	if got := saved.KeyServer.AllowedSSHKeyTypes; len(got) != 2 || got[0] != "ssh-ed25519" || got[1] != "ssh-rsa" {
		t.Errorf("allowed_ssh_key_types = %v, want the original list", got)
	}

	// The running config reflects the update too.
	running, _, err := config.GetManager().GetConfig()
	if err != nil {
		t.Fatal(err)
	}
	if running.Webhook.HostName != "other-host" {
		t.Errorf("running webhook.host_name = %q, want other-host", running.Webhook.HostName)
	}
}

// fix_perms only makes sense with check_perms on, and the config
// refuses one without the other. Turning check_perms off therefore
// fails on its own, but the pair can be turned off together in one
// configure.
func TestConfigureSettingPairsAcrossFieldRules(t *testing.T) {
	chdir(t, t.TempDir())
	writeConf(t, validConfYAML) // has check_perms: true and fix_perms: true

	err := (ConfigureCmd{}).Execute([]string{"basic.check_perms=false"})
	if err == nil || !strings.Contains(err.Error(), "fix_perms cannot be true if check_perms is false") {
		t.Fatalf("got %v, want the fix_perms rule to refuse the lone setting", err)
	}

	// Nothing was written by the refused configure.
	data, err := os.ReadFile(constants.ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != validConfYAML {
		t.Fatalf("config file was modified by a failed configure:\n%s", string(data))
	}

	if err := (ConfigureCmd{}).Execute([]string{"basic.check_perms=false", "basic.fix_perms=false"}); err != nil {
		t.Fatalf("turning the pair off together must work: %v", err)
	}

	saved, err := config.GetManager().GetSavedConfig()
	if err != nil {
		t.Fatal(err)
	}
	if saved.Basic.CheckPerms || saved.Basic.FixPerms {
		t.Fatalf("check_perms=%v fix_perms=%v, want both false", saved.Basic.CheckPerms, saved.Basic.FixPerms)
	}
}

// A configure whose settings do not validate must not write anything:
// the existing file keeps its exact previous contents, and the
// manager keeps the running config it had before.
func TestConfigureLeavesExistingFileUntouchedWhenInvalid(t *testing.T) {
	chdir(t, t.TempDir())
	writeConf(t, validConfYAML)

	if err := (ConfigureCmd{}).Execute([]string{"webhook.host_name=first-host"}); err != nil {
		t.Fatal(err)
	}

	// What the successful configure wrote is the baseline the
	// failed configure must not disturb.
	before, err := os.ReadFile(constants.ConfigPath)
	if err != nil {
		t.Fatal(err)
	}

	// An http key server URL is refused by validation (MITM
	// protection), so this configure must fail.
	err = (ConfigureCmd{}).Execute([]string{"key_server.url=http://keys.example.com/keys.txt"})
	if err == nil || !strings.Contains(err.Error(), "must use https") {
		t.Fatalf("got %v, want a validation error about https", err)
	}

	data, err := os.ReadFile(constants.ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != string(before) {
		t.Fatalf("config file was modified by a failed configure:\n%s", string(data))
	}

	// The running config is still the one from before the failure.
	running, _, err := config.GetManager().GetConfig()
	if err != nil {
		t.Fatal(err)
	}
	if running.Webhook.HostName != "first-host" {
		t.Errorf("running webhook.host_name = %q, want first-host from the successful configure", running.Webhook.HostName)
	}
	if got := running.KeyServer.URL.String(); got != "https://keys.example.com/authorized_keys.txt" {
		t.Errorf("running key_server.url = %q, want the original https URL", got)
	}
}

// A config file that fails validation can be repaired through
// configure: the file is only loaded, not validated, before the
// settings are applied — the final config is what must validate.
func TestConfigureRepairsInvalidConfig(t *testing.T) {
	chdir(t, t.TempDir())
	// Missing fetch timeout: this file predates the timeout being
	// required and would not start SKD.
	writeConf(t, "basic:\n    timer_interval_seconds: 60\nkey_server:\n    url: https://keys.example.com/keys.txt\n")

	if err := (ConfigureCmd{}).Execute([]string{"key_server.fetch_timeout_seconds=30"}); err != nil {
		t.Fatal(err)
	}

	// GetSavedConfig validates, so this is the proof that the
	// repaired file is one SKD would start with.
	saved, err := config.GetManager().GetSavedConfig()
	if err != nil {
		t.Fatalf("the repaired config must validate: %v", err)
	}
	if saved.KeyServer.FetchTimeoutSeconds.Int() != 30 {
		t.Errorf("fetch_timeout_seconds = %d, want 30", saved.KeyServer.FetchTimeoutSeconds.Int())
	}

	// The repaired config is also the running config.
	running, _, err := config.GetManager().GetConfig()
	if err != nil {
		t.Fatal(err)
	}
	if running.KeyServer.FetchTimeoutSeconds.Int() != 30 {
		t.Errorf("running fetch_timeout_seconds = %d, want 30", running.KeyServer.FetchTimeoutSeconds.Int())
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
