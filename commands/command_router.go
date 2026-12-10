package commands

import (
	"flag"
	"os"
)

// CLICommandHandler is an interface that defines the contract for a command handler.
type CLICommandHandler interface {
	Execute(args []string) error
	Name() string
	DefaultValue() any
	Description() string
}

// RegisteredCLICommands contains registered handlers. Register command handlers here.
var RegisteredCLICommands []CLICommandHandler = []CLICommandHandler{
	&CreateServiceCmd{},
	&InstallServiceCmd{},
	&RemoveServiceCmd{},
	&ConfigureCmd{},
}

type RegisteredFlag struct {
	Command CLICommandHandler
	Value   any
}

// ExecCLICommandFlagIfAny executes the command handler if the flag is set.
// If something was executed, it returns true
func ExecCLICommandFlagIfAny() bool {
	registeredFlags := registerFlags()
	flag.Parse()

	for _, registeredFlag := range registeredFlags {
		switch value := registeredFlag.Value.(type) {
		case *bool:
			if *value {
				if err := registeredFlag.Command.Execute(flag.Args()); err != nil {
					logger.Fatal("%s", err)
					os.Exit(1) // unreachable
				}
				return true
			}

		case *string:
			if *value != "" {
				if err := registeredFlag.Command.Execute(flag.Args()); err != nil {
					logger.Fatal("%s", err)
					os.Exit(1) // unreachable
				}
				return true
			}

		case *int:
			if *value != 0 {
				if err := registeredFlag.Command.Execute(flag.Args()); err != nil {
					logger.Fatal("%s", err)
					os.Exit(1) // unreachable
				}
				return true
			}
		default:
			logger.Fatal("unknown type expected by command handler.")
		}
	}
	return false
}

// Utils

// registerFlags registers the command handler as a flag.
// Currently only supports bool, string, and int types.
func registerFlags() []RegisteredFlag {
	var registeredFlags []RegisteredFlag

	for _, cmd := range RegisteredCLICommands {
		switch cmd.DefaultValue().(type) {
		case bool:
			value := flag.Bool(
				cmd.Name(),
				cmd.DefaultValue().(bool),
				cmd.Description(),
			)

			registeredFlags = append(registeredFlags, RegisteredFlag{
				Command: cmd,
				Value:   value,
			})

		case string:
			value := flag.String(
				cmd.Name(),
				cmd.DefaultValue().(string),
				cmd.Description(),
			)

			registeredFlags = append(registeredFlags, RegisteredFlag{
				Command: cmd,
				Value:   value,
			})

		case int:
			value := flag.Int(
				cmd.Name(),
				cmd.DefaultValue().(int),
				cmd.Description(),
			)

			registeredFlags = append(registeredFlags, RegisteredFlag{
				Command: cmd,
				Value:   value,
			})
		default:
			logger.Fatal("unknown type expected by command handler.")
		}
	}
	return registeredFlags
}
