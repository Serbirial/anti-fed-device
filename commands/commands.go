package commands

import (
	"discordbot/models"
)

var AllCommands = map[string]models.Command{
	HelpCommand.Name:       HelpCommand,
	PingCommand.Name:       PingCommand,
	OwnersListCommand.Name: OwnersListCommand,

	ForceSyncCommand.Name:     ForceSyncCommand,
	RollingConfigCommand.Name: RollingConfigCommand,
}
