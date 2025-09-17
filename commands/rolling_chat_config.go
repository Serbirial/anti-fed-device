package commands

import (
	"discordbot/models"
	"fmt"
	"strconv"

	"github.com/bwmarrin/discordgo"
)

// RollingConfigCommand handles hybrid commands for rolling chat per channel
var RollingConfigCommand = models.Command{
	Name:         "rollingconfig",
	Desc:         "Manage rolling chat settings for this channel.",
	Aliases:      []string{"rolling", "rcfg"},
	SlashEnabled: true,
	SlashOptions: []*discordgo.ApplicationCommandOption{
		{
			Type:        discordgo.ApplicationCommandOptionSubCommand,
			Name:        "enable",
			Description: "Enable rolling chat for this channel.",
		},
		{
			Type:        discordgo.ApplicationCommandOptionSubCommand,
			Name:        "disable",
			Description: "Disable rolling chat for this channel.",
		},
		{
			Type:        discordgo.ApplicationCommandOptionSubCommand,
			Name:        "setlimit",
			Description: "Set max number of messages for rolling chat.",
			Options: []*discordgo.ApplicationCommandOption{
				{
					Type:        discordgo.ApplicationCommandOptionInteger,
					Name:        "limit",
					Description: "Number of messages to keep",
					Required:    true,
				},
			},
		},
		{
			Type:        discordgo.ApplicationCommandOptionSubCommand,
			Name:        "show",
			Description: "Show current rolling chat configuration.",
		},
	},
	Callback: func(ctx *models.Context, args map[string]string) {
		db := ctx.Client.DB
		if db == nil {
			ctx.Send("Database not initialized.")
			return
		}

		guildID := ctx.GuildID
		channelID := ctx.ChannelID

		// Detect subcommand from args map; default to "show"
		sub := "show"
		for k := range args {
			sub = k
			break
		}

		switch sub {
		case "enable":
			_, err := db.Exec(
				`INSERT INTO channel_config (guild_id, channel_id, enabled, limit_messages) 
				VALUES (?, ?, 1, 50)
				ON CONFLICT(guild_id, channel_id) DO UPDATE SET enabled=1;`,
				guildID, channelID,
			)
			if err != nil {
				ctx.Send(fmt.Sprintf("Failed to enable rolling chat: %v", err))
				return
			}
			ctx.Send("Rolling chat enabled for this channel.")

		case "disable":
			_, err := db.Exec(
				`UPDATE channel_config SET enabled=0 WHERE guild_id=? AND channel_id=?;`,
				guildID, channelID,
			)
			if err != nil {
				ctx.Send(fmt.Sprintf("Failed to disable rolling chat: %v", err))
				return
			}
			ctx.Send("Rolling chat disabled for this channel.")

		case "setlimit":
			limitStr, ok := args["limit"]
			if !ok {
				ctx.Send("Please specify a limit.")
				return
			}
			limit, err := strconv.Atoi(limitStr)
			if err != nil || limit <= 0 {
				ctx.Send("Invalid limit value. Must be a positive integer.")
				return
			}

			_, err = db.Exec(
				`INSERT INTO channel_config (guild_id, channel_id, enabled, limit_messages)
				VALUES (?, ?, 1, ?)
				ON CONFLICT(guild_id, channel_id) DO UPDATE SET limit_messages=?;`,
				guildID, channelID, limit, limit,
			)
			if err != nil {
				ctx.Send(fmt.Sprintf("Failed to set limit: %v", err))
				return
			}
			ctx.Send(fmt.Sprintf("Rolling chat message limit set to %d.", limit))

		case "show":
			row := db.QueryRow(
				`SELECT enabled, limit_messages FROM channel_config WHERE guild_id=? AND channel_id=?`,
				guildID, channelID,
			)
			var enabled int
			var limit int
			if err := row.Scan(&enabled, &limit); err != nil {
				ctx.Send("No configuration found for this channel.")
				return
			}
			status := "disabled"
			if enabled != 0 {
				status = "enabled"
			}
			ctx.Send(fmt.Sprintf("Rolling chat is %s. Limit: %d messages.", status, limit))

		default:
			ctx.Send("Unknown subcommand.")
		}
	},
}
