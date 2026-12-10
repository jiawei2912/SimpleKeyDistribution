# Simple SSH Key Distribution
- Author: jiawei2912
- Updated: 2026-12-10

## Overview

A simple and lightweight Go program for keeping SSH keys on the installed machine up to date
against a configured file server (hosting a list of public keys).

## Features

- **Pull-based**: This program pulls, so it doesn't need to be exposed.
- **Update or Sync**: Can be configured to append or to synchronise public keys.
- **Key validation**: Fetched keys are parsed and type-checked with a Go SSH library; no external tools are required.
- **Simple Key Server**: Public keys can be hosted on anything that can serve a text file.
- **CLI Configuration**: `--configure` sets conf.yaml values from the command line.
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
- EnsureLiveKeys: If true, SKD will also check and update the authorised keys file (if necessary) each poll interval to ensure that the file is consistent with what it expects in its key log.
- AuthorisedKeysPath: The path to the authorised keys file. Defaults to ~/.ssh/authorized_keys.

### Key Server Settings
- URL: Must point to an HTTP GET endpoint that returns a text file (containing one public key per line).
- FetchTimeoutSeconds: How long before the HTTP fetch to the key server times out.
- AllowedSSHKeyTypes: Types of keys that SKD will accept. A list containing * (or no list at all) accepts every type except those in DisallowedSSHKeyTypes.
- DisallowedSSHKeyTypes: Types of keys that SKD will not accept. (Trumps allowed types if there's a conflict.)

### Webhook Settings
- Enabled: If true, SKD will send a webhook message whenever it updates the keys.
- HostName: Hostname sent in the webhook message. Defaults to the system hostname.
- WebhookURL: Webhook url.

## Installation
### Get the Files
```
git clone https://github.com/jiawei2912/SimpleKeyDistribution
```
### Configuring and Running SKD
```
./skd
```
Manually running SKD will create a default conf.yaml if a conf.yaml doesn't exist. 
Refer to the configuration section above for explanations of each setting.

Settings can also be configured directly from the command line, with the settings following the flag:
```
./skd --configure basic.check_perms=false key_server.url="https://keys.example.com/authorized_keys.txt"
```
The keys mirror the yaml keys with their section prefix: basic.timer_interval_seconds, basic.override_existing_keys,
basic.check_perms, basic.fix_perms, basic.ensure_live_keys, basic.authorised_keys_path, key_server.url,
key_server.fetch_timeout_seconds, key_server.allowed_ssh_key_types, key_server.disallowed_ssh_key_types,
webhook.enabled, webhook.host_name and webhook.url. List values are comma separated, e.g.
key_server.allowed_ssh_key_types="ssh-ed25519,ssh-rsa"; an empty value clears the list. A configure is all or
nothing: the settings must produce a valid config, and nothing is written when they do not — an existing file is
left untouched and no file is created. A conf.yaml that does not exist yet is created from the defaults plus the
given settings, which is enough to go from a fresh clone to a working SKD in one command.
Settings apply the next time SKD starts; restart the service if it is running.

## Running SKD as a Service
SKD can install itself as a systemd user service with the following command:
```
./skd --create-service
```
Alternatively, it can install then enable and run itself with:
```
./skd --install-service
```
To remove (and disable) the service, run:
```
./skd --remove-service
```

## Development

### Requirements

- Go 1.21 or newer

### Running
```sh
go run .
```

# Changelog
# 2.0.0
- Ported to Go
- Windows is no longer supported.
- Keys managed by SKD are now clearly marked with a comment.
- Command line flags added that allow SKD to insert the service file directly.
- conf.yaml can now be configured from the command line with --configure.

# 1.1.0
- Original Python Version
