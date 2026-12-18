package skd

import (
	"github.com/jiawei2912/SimpleKeyDistribution/constants"
	"github.com/jiawei2912/SimpleKeyDistribution/utils"
)

// The KeyLog stores the keys that were last managed by SKD.

func ReadKeyLog() []string {
	keys, err := utils.ReadFileLines(constants.KeyLogPath)
	if err != nil {
		logger.Info("No key log found; could be first run.")
		return nil
	}
	return keys
}

func writeKeyLog(keys []string) error {
	return utils.WriteFileLines(
		constants.KeyLogPath,
		keys,
		constants.ExpectedAuthorisedKeysPermissions,
	)
}
