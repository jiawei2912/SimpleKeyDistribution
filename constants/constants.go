package constants

const Version = "2.0.0"

const ConfigPath = "conf.yaml"
const KeyLogPath = "key_log.txt"
const ExpectedAuthorisedKeysPermissions = 0600
const SKDKeyCommentPrefix = "SKD_MANAGED:"

const SystemServiceTemplatePath = "assets/template.service"
const SystemServiceName = "skd"
const SystemServiceDescription = "Simple Key Distribution"
const SystemServiceRelDirectory = ".config/systemd/user"

var DefaultAllowedSSHKeyTypes = []string{
	"ssh-rsa",
	"ecdsa-sha2-nistp256",
	"ecdsa-sha2-nistp384",
	"ecdsa-sha2-nistp521",
	"ssh-ed25519",
}

var DefaultDisallowedSSHKeyTypes = []string{
	"ssh-dss",
}
