package commands

import (
	"github.com/jiawei2912/SimpleKeyDistribution/constants"
	"github.com/jiawei2912/SimpleKeyDistribution/utils"
)

type InstallServiceCmd struct{}

func (i InstallServiceCmd) Execute(args []string) error {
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

func (i InstallServiceCmd) Name() string {
	return "install-service"
}

func (i InstallServiceCmd) DefaultValue() any {
	return false
}

func (i InstallServiceCmd) Description() string {
	return "Create the SKD systemd user service, enable, then start it."
}
