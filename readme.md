# Simple SSH Key Distribution
- Author: jiawei2912
- Updated: 2026-12-03

## Overview

A simple and lightweight Go program for keeping SSH keys on the installed machine up to date
against a configured file server (hosting a list of public keys).

## Features

- **Pull-based**: This program pulls, so it doesn't need to be exposed.
- **Update or Sync**: Can be configured to append or to synchornise (destructive) public keys.
- **Key validation**: Fetched keys are parsed and type-checked with a Go SSH library; no external tools are required.
- **Simple Key Server**: Public keys can be hosted on anything that can serve a text file.
- **Webhook**: The script can notify a service via webhook (untested).

## Benefits

- No central server with access to all machines is required.
- As the script pulls, it will work on servers behind restrictive NATs or firewalls that restrict incoming traffic.

## Configuration
### Basic Settings
- TimerIntervalSeconds: How often SKD polls the key server.
- OverrideExistingKeys: If true, all keys are synchronised - keys that do not exist in the key server will be removed.
- CheckPerms: If true, SKD will refuse to update the authoriised key file if its permissions are too permissive.
- FixPerms: If true, SKD will attempt to fix the permissions of the authorised key file.
- EnsureLiveKeys: If true, SKD will also check and update the authorised keys file (if necessary) each poll interval to ensure that the file is consistent. The check compares the file against the key log and logs a warning for every difference it finds: in append mode every managed key must be in the file, in override mode the file must hold exactly the managed keys.
- AuthorisedKeysPath: The path to the authorised keys file. Defaults to ~/.ssh/authorized_keys.

### Key Server Settings
- URL: Must point to an HTTP GET endpoint that returns a text file (containing one public key per line).
- AllowedSSHKeyTypes: Types of keys that SKD will accept. A list containing * (or no list at all) accepts every type except those in DisallowedSSHKeyTypes.
- DisallowedSSHKeyTypes: Types of keys that SKD will not accept. This list always wins over AllowedSSHKeyTypes.

### Webhook Settings
- Enabled: If true, SKD will send a webhook message whenever it updates the keys.
- HostName: Hostname sent in the webhook message. Defaults to the system hostname.
- WebhookURL: Webhook url.

## Installation
### Get the Files
```
git clone https://github.com/jiawei2912/SimpleKeyDistribution
```
### Configure conf.json
```
cp conf.template.json conf.json
nano conf.json
```
Refer to the configuration section above for explanations of each setting.
### Running SKD
```
(TBC)
```

## Requirements

- Go 1.21 or newer (build time only; the binary has no runtime
  dependencies beyond the Go standard library and `gopkg.in/yaml.v3`)

## Build

```sh
go build -o skd .
```

```yaml
basic:
    timer_interval_seconds: 300
    override_existing_keys: true
    check_perms: true
    fix_perms: true
    ensure_live_keys: true
    authorised_keys_path: .ssh/authorized_keys
key_server:
    url: https://keys.example.com/authorized_keys.txt
    allowed_ssh_key_types:
        - ssh-rsa
        - ecdsa-sha2-nistp256
        - ecdsa-sha2-nistp384
        - ecdsa-sha2-nistp521
        - ssh-ed25519
    disallowed_ssh_key_types:
        - ssh-dss
webhook:
    enabled: false
    host_name: SKD Client
    url: ""
```

# Changelog
# 2.0.0
- Ported to Go
- Windows is no longer supported.
- Keys managed by SKD are now clearly marked with a comment.

# 1.1.0
- Original Python Version
