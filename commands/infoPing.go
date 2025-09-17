package commands

import (
	"discordbot/models"
	"time"

	"github.com/bwmarrin/discordgo"
)

var PingCommand = models.Command{
	Name:         "ping",
	Desc:         "Shows the bot's ping.",
	Aliases:      []string{"p"},
	SlashEnabled: true,
	SlashOptions: []*discordgo.ApplicationCommandOption{}, // no args needed
	Callback:     pingCommand,
}

func pingCommand(ctx *models.Context, args map[string]string) {
	var latency time.Duration = ctx.Client.Session.HeartbeatLatency().Round(time.Millisecond)
	ctx.Send(latency.String())
}
