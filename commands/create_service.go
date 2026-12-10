package commands

import (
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

type CreateServiceCmd struct {
}

func (c CreateServiceCmd) Execute(args []string) error {
	if err := createService(); err != nil {
		return err
	}

	logger.Info("Enable and start the service with:")
	logger.Info("    systemctl --user enable --now %s", constants.SystemServiceName)
	return nil
}

func (c CreateServiceCmd) Name() string {
	return "create-service"
}

func (c CreateServiceCmd) DefaultValue() any {
	return false
}

func (c CreateServiceCmd) Description() string {
	return "Create a systemd user unit file for SKD."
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

	unitPath, err := GetUserServiceFilePath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(unitPath), 0o755); err != nil {
		return err
	}

	// Get template, prep it
	systemServiceTemplate, err := getServiceFileTemplate()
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

// Utils

func GetUserServiceFilePath() (string, error) {
	serviceDir, err := utils.GetUserServiceFileDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(serviceDir, constants.SystemServiceName+".service"), nil
}

func getServiceFileTemplate() (*template.Template, error) {
	return template.ParseFS(config.GetManager().GetAssets(), constants.SystemServiceTemplatePath)
}
