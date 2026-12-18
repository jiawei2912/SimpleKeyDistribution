package config

import (
	"embed"
	"os"
	"sync"

	"github.com/jiawei2912/SimpleKeyDistribution/constants"
)

// I know this seems like a strange wrapper, but Config once contained
// more fields and I'm keeping it like this just in case other fields
// ever make a return

type Config struct {
	yamlConfig
}

type Manager struct {
	config      *Config
	assets      embed.FS
	initialised bool
}

var (
	manager           *Manager
	initManagerOnce   sync.Once
	configManagerOnce sync.Once
)

// GetManager returns the singleton instance of the Manager.
func GetManager() *Manager {
	initManagerOnce.Do(func() {
		manager = &Manager{
			initialised: false,
			config:      &Config{},
		}
	})
	return manager
}

type ManagerConfig struct {
	Assets embed.FS
}

// ConfigureManager configures additional resources for the Manager.
// This isn't baked into GetManager because it would complicate just getting
// the manager, and it isn't baked into some sort of InitManager function because
// these additional resources are not technically required for the manager to function.
func (m *Manager) ConfigureManager(cfg ManagerConfig) {
	configManagerOnce.Do(func() {
		m.assets = cfg.Assets
	})
}

func (m *Manager) GetAssets() embed.FS {
	return m.assets
}

func (m *Manager) IsInitialised() bool {
	return m.initialised
}

// GetConfig returns a copy of config. It may return an error the first time it is called if
// the config file cannot be loaded or is invalid
func (m *Manager) GetConfig() (Config, bool, error) {
	if !m.initialised {
		yamlCfg, created, err := loadConfig(constants.ConfigPath)
		if err != nil {
			return Config{}, created, err
		}

		m.config.yamlConfig = yamlCfg

		if created {
			return *m.config, created, nil
		}
		if err = ValidateYamlConfig(m.config.yamlConfig); err != nil {
			return Config{}, created, err
		}
		m.initialised = true
	}
	// We're technically returning a shallow copy, but since all the vars are
	// primitives (or slices that no one mutates), it doesn't matter.
	return *m.config, false, nil
}

// MarshalYAML exposes the wrapped yamlConfig so a Config can be
// marshalled (and logged) as YAML from outside the package.
func (c Config) MarshalYAML() (any, error) {
	return c.yamlConfig, nil
}

// ============= Life Cycle Methods - Really for the Agent's Use =============

// Reload forces the manager to reload the config file and re-validate it.
func (m *Manager) Reload() error {
	yamlCfg, _, err := loadConfig(constants.ConfigPath)
	if err != nil {
		return err
	}
	if err = ValidateYamlConfig(yamlCfg); err != nil {
		return err
	}
	m.config.yamlConfig = yamlCfg
	m.initialised = true
	return nil
}

func (m *Manager) ReloadWith(newCfg Config) error {
	if err := ValidateYamlConfig(newCfg.yamlConfig); err != nil {
		return err
	}
	m.config = &newCfg
	m.initialised = true
	return nil
}

func (m *Manager) SaveRunningConfig() error {
	if _, err := os.Stat(constants.ConfigPath); err == nil {
		configBakPath := constants.ConfigPath + ".bak"
		if err := os.Rename(constants.ConfigPath, configBakPath); err != nil {
			return err
		}
	}
	err := saveConfig(constants.ConfigPath, m.config.yamlConfig)
	if err != nil {
		return err
	}
	return nil
}

// GetSavedConfig returns a copy of the config that was last saved to disk.
// This may NOT be identical to the running config
func (m *Manager) GetSavedConfig() (Config, error) {
	yamlCfg, _, err := loadConfig(constants.ConfigPath)
	if err != nil {
		return Config{}, err
	}
	if err = ValidateYamlConfig(yamlCfg); err != nil {
		return Config{}, err
	}
	return Config{yamlConfig: yamlCfg}, nil
}

// GetSavedConfigOrDefaults returns a copy of the saved config or the default config
// if the saved config does not exist. Unlike GetSavedConfig, this method
// does NOT validate the config. It's intended for an init scenario or for the
// CLI tool to allow it to repair an invalid config.
func (m *Manager) GetSavedConfigOrDefaults() (Config, error) {
	if _, err := os.Stat(constants.ConfigPath); err != nil {
		if os.IsNotExist(err) {
			return Config{yamlConfig: getDefaultYamlConfig()}, nil
		}
		return Config{}, err
	}
	yamlCfg, _, err := loadConfig(constants.ConfigPath)
	if err != nil {
		return Config{}, err
	}
	return Config{yamlConfig: yamlCfg}, nil
}

func (m *Manager) SaveConfig(cfg Config) error {
	if err := ValidateYamlConfig(cfg.yamlConfig); err != nil {
		return err
	}
	return saveConfig(constants.ConfigPath, cfg.yamlConfig)
}
