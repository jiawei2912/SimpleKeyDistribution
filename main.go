package main

import (
	"embed"
	"flag"
	"fmt"
	"time"

	"github.com/jiawei2912/SimpleKeyDistribution/config"
	"github.com/jiawei2912/SimpleKeyDistribution/constants"
	"github.com/jiawei2912/SimpleKeyDistribution/monitor"
	"github.com/jiawei2912/SimpleKeyDistribution/notification"
	"github.com/jiawei2912/SimpleKeyDistribution/service_helper"
	"github.com/jiawei2912/SimpleKeyDistribution/skd"
	"github.com/jiawei2912/SimpleKeyDistribution/utils/mylogger"
	"gopkg.in/yaml.v3"
)

//go:embed assets/*
var assets embed.FS

var cfg config.Config
var logger = mylogger.GetLogger()

func main() {
	cfgMgr := config.GetManager()
	cfgMgr.ConfigureManager(config.ManagerConfig{Assets: assets})

	// Handle commands if any
	createService := flag.Bool("create-service", false, "create a systemd user service file for SKD and exit")
	installService := flag.Bool("install-service", false, "create the SKD systemd user service, enable and start it, and exit")
	removeService := flag.Bool("remove-service", false, "remove the SKD systemd user service file and exit")
	flag.Parse()

	if *createService {
		if err := service_helper.CreateService(); err != nil {
			logger.Fatal("%s", err)
		}
		return
	}
	if *installService {
		if err := service_helper.InstallService(); err != nil {
			logger.Fatal("%s", err)
		}
		return
	}
	if *removeService {
		if err := service_helper.RemoveService(); err != nil {
			logger.Fatal("%s", err)
		}
		return
	}

	// Normal Run
	runningCfg, created, err := cfgMgr.GetConfig()
	if err != nil {
		logger.Fatal("%s", err)
	}
	cfg = runningCfg

	logger.Info("Starting Simple Key Distribution %s...", verNum)
	logger.Info("Configuration settings:")
	if settings, err := yaml.Marshal(cfg); err == nil {
		logger.Info("%s", string(settings))
	}

	if created {
		logger.Info("No configuration file was found, a default has been written to %s. Configure SKD and restart the service.", constants.ConfigPath)
		return
	}

	if cfg.Basic.CheckPerms {
		if err := assertAuthorisedKeysPermsAsExpected(); err != nil {
			logger.Fatal("%s", err)
		}
	}

	logger.Info("Starting Simple Key Distribution...")
	runMonitor()
}

func runMonitor() {
	mon := monitor.NewMonitor(&cfg, skd.ReadKeyLog())
	keysChanged := mon.Subscribe()
	mon.Start()

	ensureTimer := time.NewTimer(time.Duration(cfg.Basic.TimerIntervalSeconds) * time.Second)
	if !cfg.Basic.EnsureLiveKeys {
		ensureTimer.Stop()
	}

	retryTimer := time.NewTimer(0)
	// disarm the timer
	if !retryTimer.Stop() {
		<-retryTimer.C
	}

	for {
		select {
		case <-keysChanged:
			keysChanged = mon.Subscribe()
			if cfg.Basic.CheckPerms {
				if err := assertAuthorisedKeysPermsAsExpected(); err != nil {
					logger.Error("Refused to update authorised keys: %v", err)
					retryTimer.Reset(30 * time.Second)
					continue
				}
			}
			processUpdatedKeys(mon.GetKeys())

		case <-retryTimer.C:
			if cfg.Basic.CheckPerms {
				if err := assertAuthorisedKeysPermsAsExpected(); err != nil {
					logger.Error("Refused to update authorised keys: %v", err)
					retryTimer.Reset(30 * time.Second)
					continue
				}
			}
			processUpdatedKeys(mon.GetKeys())

		case <-ensureTimer.C:
			ensureTimer.Reset(time.Duration(cfg.Basic.TimerIntervalSeconds) * time.Second)
			if cfg.Basic.CheckPerms {
				if err := assertAuthorisedKeysPermsAsExpected(); err != nil {
					logger.Error("Refused to ensure authorised keys: %v", err)
					retryTimer.Reset(30 * time.Second)
					continue
				}
			}

			asExpected, err := checkAuthorisedKeysAsExpected()
			if err != nil {
				logger.Error("Could not check whether the authorised keys file is as expected: %v", err)
				continue
			}
			if !asExpected {
				logger.Warning("The authorised keys file is not as expected. Repairing...")
				processUpdatedKeys(mon.GetKeys())
			}

		}

	}
}

// assertAuthorisedKeysPermsAsExpected throws an error if the authorised keys files
// has the wrong permissions and it couldn't fix it.
func assertAuthorisedKeysPermsAsExpected() error {
	ok, err := skd.CheckAuthorisedKeysPermissions(cfg.Basic.AuthorisedKeysPath)
	if err != nil {
		return err
	}
	if ok {
		return nil
	}
	if !cfg.Basic.FixPerms {
		return fmt.Errorf("authorized_keys does not have correct permissions (0600)")
	}
	logger.Info("FixPerms is true. Attempting to fix permissions of authorized_keys...")
	if err := skd.FixAuthorisedKeysPermissions(cfg.Basic.AuthorisedKeysPath); err != nil {
		logger.Error("Could not set permissions for authorized_keys: %v", err)
		return err
	}
	return nil
}

// checkAuthorisedKeysAsExpected reports whether the authorised keys
// file matches what SKD expects
func checkAuthorisedKeysAsExpected() (bool, error) {
	missingKeys, extraKeys, err := skd.CheckAuthorisedKeysAsExpected(cfg.Basic.AuthorisedKeysPath)
	if err != nil {
		return false, err
	}

	asExpected := true
	for _, key := range missingKeys {
		logger.Warning("Authorised keys file %s is missing a key recorded in the key log: %s", cfg.Basic.AuthorisedKeysPath.String(), key)
		asExpected = false
	}
	if cfg.Basic.OverrideExistingKeys {
		for _, line := range extraKeys {
			logger.Warning("Authorised keys file %s holds a line that is not in the key log: %s", cfg.Basic.AuthorisedKeysPath.String(), line)
			asExpected = false
		}
	}
	return asExpected, nil
}

// processUpdatedKeys updates the authorized_keys file with the provided keys.
func processUpdatedKeys(keys []string) {
	var successMsg string
	var errMsg string

	if err := skd.SyncAuthorisedKeys(cfg.Basic.AuthorisedKeysPath, keys, cfg.Basic.OverrideExistingKeys); err != nil {
		errMsg = fmt.Sprintf("Error updating authorised keys at %s: %v", cfg.Basic.AuthorisedKeysPath.String(), err)
	} else if cfg.Basic.OverrideExistingKeys {
		successMsg = fmt.Sprintf("Synchronised %s with reference keys.", cfg.Basic.AuthorisedKeysPath.String())
	} else {
		successMsg = fmt.Sprintf("Updated %s with reference keys.", cfg.Basic.AuthorisedKeysPath.String())
	}

	msg := errMsg
	if msg == "" {
		msg = successMsg
	}

	if cfg.Webhook.Enabled {
		status := "success"
		if errMsg != "" {
			status = "error"
		}
		if webhookErr := notification.SendWebhookNotification(msg, status); webhookErr != "" {
			logger.Error("%s", webhookErr)
		}
	}

	if errMsg != "" {
		logger.Error("%s", errMsg)
	} else {
		logger.Info("%s", successMsg)
	}
}
