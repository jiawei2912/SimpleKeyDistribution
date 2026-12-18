package skd

import (
	"os"
	"path"
	"strings"

	"github.com/jiawei2912/SimpleKeyDistribution/constants"
	"golang.org/x/crypto/ssh"

	"github.com/jiawei2912/SimpleKeyDistribution/config"
	"github.com/jiawei2912/SimpleKeyDistribution/utils"
	"github.com/jiawei2912/SimpleKeyDistribution/utils/mylogger"
)

var logger = mylogger.GetLogger()

func resolveKeyPath(keyPath config.PathString) (string, error) {
	if keyPath.IsAbsolute() {
		return keyPath.String(), nil
	}
	userHomeDir, err := utils.GetUserHomeDir()
	if err != nil {
		return "", err
	}
	fullPath := path.Join(userHomeDir, keyPath.String())
	return fullPath, nil
}

func insertSKDCommentPrefix(key string) (string, error) {
	pubKey, comment, options, _, err := ssh.ParseAuthorizedKey([]byte(key))
	if err != nil {
		return "", err
	}

	comment = constants.SKDKeyCommentPrefix + comment

	result := ""

	if len(options) > 0 {
		result += strings.Join(options, ",") + " "
	}

	result += strings.TrimSpace(string(ssh.MarshalAuthorizedKey(pubKey)))
	result += " " + comment

	return result, nil
}

func SyncAuthorisedKeys(keyPath config.PathString, fetchedKeys []string, override bool) error {
	authorisedKeysPath, err := resolveKeyPath(keyPath)
	if err != nil {
		return err
	}

	previousKeys := ReadKeyLog()
	removedKeys, addedKeys := utils.GetDiffBetweenLists(previousKeys, fetchedKeys)

	_, otherLiveKeys, err := readAuthorisedKeys(authorisedKeysPath, previousKeys)
	if err != nil {
		return err
	}

	newLines := make([]string, 0, len(fetchedKeys))
	writtenSKDKeys := make([]string, 0, len(fetchedKeys))
	for _, key := range fetchedKeys {
		s, err := insertSKDCommentPrefix(key)
		if err != nil {
			// This really shouldn't trigger but JIC
			logger.Warning("Skipping unparseable SKD key: %v", err)
			continue
		}
		newLines = append(newLines, s)
		writtenSKDKeys = append(writtenSKDKeys, key)
	}

	if !override {
		newLines = append(newLines, otherLiveKeys...)
	}

	if err := os.MkdirAll(path.Dir(authorisedKeysPath), 0o755); err != nil {
		return err
	}
	if err := utils.WriteFileLines(authorisedKeysPath, newLines, constants.ExpectedAuthorisedKeysPermissions); err != nil {
		return err
	}
	logger.Info("authorised keys successfully updated.")
	// Print out changes
	logger.Info("Newly Added Keys: " + strings.Join(addedKeys, "\n"))
	logger.Info("Removed Keys: " + strings.Join(removedKeys, "\n"))

	err = writeKeyLog(writtenSKDKeys)
	if err != nil {
		logger.Warning("key_log could not be updated. " +
			"The logs of which keys were added and/or removed may not be accurate and stale keys may be left in the authorised keys file.")
	}
	return nil
}
