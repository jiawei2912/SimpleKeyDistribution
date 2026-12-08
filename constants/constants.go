package constants

const ConfigPath = "conf.yaml"
const KeyLogPath = "key_log.txt"
const ExpectedAuthorisedKeysPermissions = 0600
const SKDKeyCommentPrefix = "SKD_MANAGED:"

var DefaultSSHPublicKeyTypes = []string{
	"ssh-rsa",
	"ecdsa-sha2-nistp256",
	"ecdsa-sha2-nistp384",
	"ecdsa-sha2-nistp521",
	"ssh-ed25519",
}

var DisallowedSSHPublicKeysTypes = []string{
	"ssh-dss",
}
