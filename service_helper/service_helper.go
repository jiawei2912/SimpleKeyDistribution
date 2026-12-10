package service_helper

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"text/template"

	"github.com/jiawei2912/SimpleKeyDistribution/config"
	"github.com/jiawei2912/SimpleKeyDistribution/constants"
	"github.com/jiawei2912/SimpleKeyDistribution/utils"
	"github.com/jiawei2912/SimpleKeyDistribution/utils/mylogger"
)

var logger = mylogger.GetLogger()

// CreateService writes the systemd user unit file for SKD and tells
// the user how to enable and start it.
func CreateService() error {
	if err := createService(); err != nil {
		return err
	}

	logger.Info("Enable and start the service with:")
	logger.Info("    systemctl --user enable --now %s", constants.SystemServiceName)
	return nil
}

// InstallService creates the service then enables and runs it.
func InstallService() error {
	if err := createService(); err != nil {
		return err
	}

	if err := utils.SystemctlDaemonReload(); err != nil {
		logger.Error("Could not reload systemd: %v", err)
		return err
	}

	if err := utils.SystemctlEnable(constants.SystemServiceName); err != nil {
		logger.Error("Could not enable the service: %v", err)
		return err
	}
	logger.Info("%s enabled.", constants.SystemServiceName)

	if utils.IsSystemctlServiceActive(constants.SystemServiceName) {
		if err := utils.SystemctlRestart(constants.SystemServiceName); err != nil {
			logger.Error("Could not restart the service: %v", err)
			return err
		}
		logger.Info("%s restarted.", constants.SystemServiceName)
	} else {
		if err := utils.SystemctlStart(constants.SystemServiceName); err != nil {
			logger.Error("Could not start the service: %v", err)
			return err
		}
		logger.Info("%s started.", constants.SystemServiceName)
	}
	return nil
}

// createService writes the systemd user unit file for SKD.
func createService() error {
	// Prep Vars and destination
	execPath, err := os.Executable()
	if err != nil {
		return err
	}
	workingDir, err := os.Getwd()
	if err != nil {
		return err
	}

	unitPath, err := getUnitFilePath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(unitPath), 0o755); err != nil {
		return err
	}

	// Get template, prep it
	systemServiceTemplate, err := getServiceTemplate()
	if err != nil {
		return err
	}
	var serviceUnit strings.Builder
	if err := systemServiceTemplate.Execute(&serviceUnit, struct {
		Description      string
		ExecStart        string
		WorkingDirectory string
	}{
		Description:      constants.SystemServiceDescription,
		ExecStart:        utils.QuotePathIfNeeded(execPath),
		WorkingDirectory: utils.QuotePathIfNeeded(workingDir),
	}); err != nil {
		return err
	}

	// Write
	if err := os.WriteFile(unitPath, []byte(serviceUnit.String()), 0o644); err != nil {
		return err
	}

	logger.Info("SKD service file created at %s.", unitPath)
	logger.Info("Note: The service file assumes the SKD binary is located at %s. If you shift the binary, please re-create the service file.", workingDir)
	return nil
}

func RemoveService() error {
	unitPath, err := getUnitFilePath()
	if err != nil {
		return err
	}

	if _, err := os.Lstat(unitPath); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			logger.Info("No SKD service file was found at %s.", unitPath)
			return nil
		}
		return err
	}

	if utils.IsSystemctlServiceActive(constants.SystemServiceName) {
		if err := utils.SystemctlStop(constants.SystemServiceName); err != nil {
			logger.Error("Could not stop the service: %v", err)
			return err
		}
	}

	if utils.IsSystemctlServiceEnabled(constants.SystemServiceName) {
		if err := utils.SystemctlDisable(constants.SystemServiceName); err != nil {
			logger.Error("Could not disable the service: %v", err)
			return err
		}
	}

	if err := os.Remove(unitPath); err != nil {
		return err
	}

	logger.Info("SKD service file at %s removed.", unitPath)
	return nil
}

// Utils
func getUnitFilePath() (string, error) {
	serviceDir, err := utils.GetUserServiceFilePath()
	if err != nil {
		return "", err
	}
	return filepath.Join(serviceDir, constants.SystemServiceName+".service"), nil
}

func getServiceTemplate() (*template.Template, error) {
	// The package-level ParseFS names the returned template after the
	// file's base name, so executing it renders the file. Building with
	// template.New instead would leave the executed template empty:
	// the file's contents live under a different name than the one
	// New created.
	return template.ParseFS(config.GetManager().GetAssets(), constants.SystemServiceTemplatePath)
}
