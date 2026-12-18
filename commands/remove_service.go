package commands

import (
	"errors"
	"os"

	"github.com/jiawei2912/SimpleKeyDistribution/constants"
	"github.com/jiawei2912/SimpleKeyDistribution/utils"
)

type RemoveServiceCmd struct{}

func (r RemoveServiceCmd) Execute(args []string) error {
	unitPath, err := GetUserServiceFilePath()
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

func (r RemoveServiceCmd) Name() string {
	return "remove-service"
}

func (r RemoveServiceCmd) DefaultValue() any {
	return false
}

func (r RemoveServiceCmd) Description() string {
	return "Remove the SKD systemd user service file."
}
