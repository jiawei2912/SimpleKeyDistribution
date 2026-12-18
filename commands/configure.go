package commands

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/jiawei2912/SimpleKeyDistribution/config"
	"github.com/jiawei2912/SimpleKeyDistribution/constants"
	"gopkg.in/yaml.v3"
)

type ConfigureCmd struct{}

func (c ConfigureCmd) Execute(args []string) error {
	if len(args) == 0 {
		return errors.New("no settings given; expected arguments like basic.check_perms=false")
	}

	cfg, err := config.GetManager().GetSavedConfigOrDefaults()
	if err != nil {
		return err
	}

	for _, setting := range args {
		key, value, err := parseSetting(setting)
		if err != nil {
			return err
		}
		if err := setSetting(&cfg, key, value); err != nil {
			return err
		}
	}

	mgr := config.GetManager()
	// Call reload so that the config manager gets to validate the config directly.
	if err := mgr.ReloadWith(cfg); err != nil {
		return fmt.Errorf("the settings do not produce a valid config: %w", err)
	}

	// Save to disk.
	if err := mgr.SaveConfig(cfg); err != nil {
		return fmt.Errorf("could not write the configured settings to %s: %w", constants.ConfigPath, err)
	}

	for _, setting := range args {
		logger.Info("Set %s", setting)
	}
	logger.Info("Configuration written to %s.", constants.ConfigPath)
	return nil
}

func (c ConfigureCmd) Name() string {
	return "configure"
}

func (c ConfigureCmd) DefaultValue() any {
	return false
}

func (c ConfigureCmd) Description() string {
	return "Apply section.key=value settings to conf.yaml."
}

// parseSetting splits a key=value argument.
func parseSetting(setting string) (key, value string, err error) {
	key, value, found := strings.Cut(setting, "=")
	key = strings.TrimSpace(key)
	value = strings.TrimSpace(value)
	if !found || key == "" {
		return "", "", fmt.Errorf("invalid setting %q: expected section.key=value", setting)
	}
	return key, value, nil
}

// setSetting sets one setting into the given config.
func setSetting(cfg *config.Config, key, value string) error {
	switch key {
	case "basic.timer_interval_seconds":
		n, err := parsePositiveIntSetting(key, value)
		if err != nil {
			return err
		}
		cfg.Basic.TimerIntervalSeconds = n

	case "basic.override_existing_keys":
		b, err := parseBoolSetting(key, value)
		if err != nil {
			return err
		}
		cfg.Basic.OverrideExistingKeys = b

	case "basic.check_perms":
		b, err := parseBoolSetting(key, value)
		if err != nil {
			return err
		}
		cfg.Basic.CheckPerms = b

	case "basic.fix_perms":
		b, err := parseBoolSetting(key, value)
		if err != nil {
			return err
		}
		cfg.Basic.FixPerms = b

	case "basic.ensure_live_keys":
		b, err := parseBoolSetting(key, value)
		if err != nil {
			return err
		}
		cfg.Basic.EnsureLiveKeys = b

	case "basic.authorised_keys_path":
		p, err := parsePathSetting(key, value)
		if err != nil {
			return err
		}
		cfg.Basic.AuthorisedKeysPath = p

	case "key_server.url":
		u, err := parseURLSetting(key, value)
		if err != nil {
			return err
		}
		cfg.KeyServer.URL = u

	case "key_server.fetch_timeout_seconds":
		n, err := parsePositiveIntSetting(key, value)
		if err != nil {
			return err
		}
		cfg.KeyServer.FetchTimeoutSeconds = n

	case "key_server.allowed_ssh_key_types":
		cfg.KeyServer.AllowedSSHKeyTypes = parseListSetting(value)

	case "key_server.disallowed_ssh_key_types":
		cfg.KeyServer.DisallowedSSHKeyTypes = parseListSetting(value)

	case "webhook.enabled":
		b, err := parseBoolSetting(key, value)
		if err != nil {
			return err
		}
		cfg.Webhook.Enabled = b

	case "webhook.host_name":
		cfg.Webhook.HostName = value

	case "webhook.url":
		u, err := parseURLSetting(key, value)
		if err != nil {
			return err
		}
		cfg.Webhook.WebhookURL = u

	default:
		return fmt.Errorf("unknown setting %q", key)
	}
	return nil
}

// Parsers for the command line arg values

func parseBoolSetting(key, value string) (bool, error) {
	// ParseBool is stricter than yaml.Unmarshal (only accepts true or false)
	b, err := strconv.ParseBool(value)
	if err != nil {
		return false, fmt.Errorf("%s: value must be true or false, got %q", key, value)
	}
	return b, nil
}

func parsePositiveIntSetting(key, value string) (config.PositiveInt, error) {
	var n config.PositiveInt
	if err := yaml.Unmarshal([]byte(value), &n); err != nil {
		return 0, fmt.Errorf("%s: %w", key, err)
	}
	return n, nil
}

func parseURLSetting(key, value string) (config.URLString, error) {
	var u config.URLString
	if err := yaml.Unmarshal([]byte(value), &u); err != nil {
		return "", fmt.Errorf("%s: %w", key, err)
	}
	return u, nil
}

func parsePathSetting(key, value string) (config.PathString, error) {
	var p config.PathString
	if err := yaml.Unmarshal([]byte(value), &p); err != nil {
		return "", fmt.Errorf("%s: %w", key, err)
	}
	return p, nil
}

func parseListSetting(value string) []string {
	if value == "" {
		return nil
	}
	entries := strings.Split(value, ",")
	list := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry = strings.TrimSpace(entry); entry != "" {
			list = append(list, entry)
		}
	}
	return list
}
