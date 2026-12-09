package skd

import (
	"golang.org/x/crypto/ssh"

	"github.com/jiawei2912/SimpleKeyDistribution/config"
	"github.com/jiawei2912/SimpleKeyDistribution/utils"
)

// readAuthorisedKeys reads the authorized_keys file and splits its
// lines into skdKeys (based on previousSKDKeys) and otherKeys
func readAuthorisedKeys(keyFilePath string, previousSKDKeys []string) (skdKeys, otherKeys []string, err error) {
	lines, err := utils.ReadFileLines(keyFilePath)
	if err != nil {
		return nil, nil, err
	}

	prevKeyFingerprints := getKeyFingerprints(previousSKDKeys)

	for _, line := range lines {
		fingerprint, ok := getKeyFingerprint(line)
		if !ok {
			logger.Warning("SKD could not parse line as a key: %s", line)
			otherKeys = append(otherKeys, line)
			continue
		}

		if prevKeyFingerprints[fingerprint] {
			skdKeys = append(skdKeys, line)
		} else {
			otherKeys = append(otherKeys, line)
		}
	}
	return skdKeys, otherKeys, nil
}

func getKeyFingerprint(line string) (string, bool) {
	pubKey, _, _, _, err := ssh.ParseAuthorizedKey([]byte(line))
	if err != nil {
		return "", false
	}
	return string(pubKey.Marshal()), true
}

func getKeyFingerprints(lines []string) map[string]bool {
	fingerprints := make(map[string]bool, len(lines))
	for _, line := range lines {
		if fingerprint, ok := getKeyFingerprint(line); ok {
			fingerprints[fingerprint] = true
		} else {
			logger.Warning("SKD could not parse line as a key: %s", line)
		}
	}
	return fingerprints
}

func CheckAuthorisedKeysAsExpected(keyPath config.PathString) (missingKeys, extraKeys []string, err error) {
	authorisedKeysPath, err := resolveKeyPath(keyPath)
	if err != nil {
		return nil, nil, err
	}

	expectedKeys := ReadKeyLog()
	skdKeys, extraKeys, err := readAuthorisedKeys(authorisedKeysPath, expectedKeys)
	if err != nil {
		return nil, nil, err
	}

	// A key log key with no line of its own in the file is missing.
	liveFingerprints := getKeyFingerprints(skdKeys)
	for _, key := range expectedKeys {
		fingerprint, ok := getKeyFingerprint(key)
		if !ok {
			// Unparseable entries were already warned about by
			// readAuthorisedKeys.
			continue
		}
		if !liveFingerprints[fingerprint] {
			missingKeys = append(missingKeys, key)
		}
	}

	return missingKeys, extraKeys, nil
}
