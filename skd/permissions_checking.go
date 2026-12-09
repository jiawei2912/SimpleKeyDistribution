package skd

import (
	"errors"
	"os"

	"github.com/jiawei2912/SimpleKeyDistribution/config"
	"github.com/jiawei2912/SimpleKeyDistribution/constants"
)

// CheckAuthorisedKeysPermissions checks that authorized_keys has correct permissions
// Returns true if the file doesn't exist.
func CheckAuthorisedKeysPermissions(keyPath config.PathString) (bool, error) {
	pathToCheck, err := resolveKeyPath(keyPath)
	if err != nil {
		return false, err
	}

	// Check if file exists
	info, err := os.Lstat(pathToCheck)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return true, nil
		}
		return false, err
	}

	if info.Mode().Perm() != constants.ExpectedAuthorisedKeysPermissions {
		return false, nil
	}
	return true, nil
}

// FixAuthorisedKeysPermissions fixes the permissions of authorized_keys
func FixAuthorisedKeysPermissions(keyPath config.PathString) error {
	pathToFix, err := resolveKeyPath(keyPath)
	if err != nil {
		return err
	}

	if err := os.Chmod(pathToFix, constants.ExpectedAuthorisedKeysPermissions); err != nil {
		return err
	}
	return nil
}
