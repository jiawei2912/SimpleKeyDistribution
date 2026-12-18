package config

import (
	"fmt"
	"net/url"
	"os"
	"slices"
	"strings"

	"github.com/jiawei2912/SimpleKeyDistribution/constants"
	"github.com/jiawei2912/SimpleKeyDistribution/utils"
	"gopkg.in/yaml.v3"
)

type yamlConfig struct {
	Basic struct {
		TimerIntervalSeconds PositiveInt `yaml:"timer_interval_seconds"`
		OverrideExistingKeys bool        `yaml:"override_existing_keys"`
		CheckPerms           bool        `yaml:"check_perms"`
		FixPerms             bool        `yaml:"fix_perms"`
		AuthorisedKeysPath   PathString  `yaml:"authorised_keys_path"`
		EnsureLiveKeys       bool        `yaml:"ensure_live_keys"`
	} `yaml:"basic"`
	KeyServer struct {
		URL                   URLString   `yaml:"url"`
		FetchTimeoutSeconds   PositiveInt `yaml:"fetch_timeout_seconds"`
		AllowedSSHKeyTypes    []string    `yaml:"allowed_ssh_key_types"`
		DisallowedSSHKeyTypes []string    `yaml:"disallowed_ssh_key_types"`
	} `yaml:"key_server"`
	Webhook struct {
		Enabled    bool      `yaml:"enabled"`
		HostName   string    `yaml:"host_name"`
		WebhookURL URLString `yaml:"url"`
	} `yaml:"webhook"`
}

func getDefaultYamlConfig() yamlConfig {
	var cfg yamlConfig
	cfg.Basic.TimerIntervalSeconds = 300
	cfg.Basic.OverrideExistingKeys = true
	cfg.Basic.CheckPerms = true
	cfg.Basic.FixPerms = true
	cfg.Basic.EnsureLiveKeys = true
	// If it's relative, resolve it against $HOME.
	cfg.Basic.AuthorisedKeysPath = PathString(".ssh/authorized_keys")

	cfg.KeyServer.URL = ""
	cfg.KeyServer.FetchTimeoutSeconds = 30
	cfg.KeyServer.AllowedSSHKeyTypes = slices.Clone(constants.DefaultAllowedSSHKeyTypes)
	cfg.KeyServer.DisallowedSSHKeyTypes = slices.Clone(constants.DefaultDisallowedSSHKeyTypes)

	cfg.Webhook.Enabled = false
	cfg.Webhook.HostName = hostname()
	cfg.Webhook.WebhookURL = ""
	return cfg
}

// GetConfig returns the configuration file specified at path or
// a default config if none exists. Warning: there is no
// guarantee that the config file contains sensible values.
// Note: the bool returned is True if a default config was created
func loadConfig(path string) (yamlConfig, bool, error) {
	// If it doesn't exist, create, save, and return the default config
	if _, err := os.Stat(path); os.IsNotExist(err) {

		cfg := getDefaultYamlConfig()
		data, err := yaml.Marshal(&cfg)
		if err != nil {
			return cfg, false, err
		}
		if err = os.WriteFile(path, data, 0644); err != nil {
			return cfg, false, err
		}
		return cfg, true, nil
	}
	// Else, load the config
	data, err := os.ReadFile(path)
	if err != nil {
		return yamlConfig{}, false, err
	}
	var cfg yamlConfig
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return yamlConfig{}, false, err
	}
	return cfg, false, nil
}

// ValidateYamlConfig checks that the config fits business rules.
func ValidateYamlConfig(cfg yamlConfig) error {

	if cfg.Basic.TimerIntervalSeconds.Int() <= 0 {
		return fmt.Errorf("timer interval must be positive")
	}

	//keyServer
	keyServerURL := strings.TrimSpace(cfg.KeyServer.URL.String())
	if keyServerURL == "" {
		return fmt.Errorf("key server URL cannot be empty")
	}
	parsedURL, err := url.Parse(keyServerURL)
	if err != nil {
		return fmt.Errorf("invalid key server URL %q: %w", keyServerURL, err)
	}
	if parsedURL.Scheme != "https" && !utils.IsLocalhost(parsedURL.Hostname()) {
		return fmt.Errorf("key server URL %q must use https; http is only permitted for localhost to protect against man in the middle attacks", keyServerURL)
	}

	if cfg.KeyServer.FetchTimeoutSeconds.Int() <= 0 {
		return fmt.Errorf("fetch timeout must be positive")
	}

	if cfg.Basic.FixPerms && !cfg.Basic.CheckPerms {
		return fmt.Errorf("fix_perms cannot be true if check_perms is false")
	}

	//webHook
	if cfg.Webhook.Enabled && strings.TrimSpace(cfg.Webhook.WebhookURL.String()) == "" {
		return fmt.Errorf("webhook URL cannot be empty when the webhook is enabled")
	}
	return nil
}

func saveConfig(path string, cfg yamlConfig) error {
	data, err := yaml.Marshal(&cfg)
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, data, 0644); err != nil {
		return err
	}
	return nil
}

func hostname() string {
	name, err := os.Hostname()
	if err != nil {
		return ""
	}
	return name
}
