package commands

import (
	"discordbot/models"
	"discordbot/utils/checks"
	"fmt"
	"log"

	"github.com/bwmarrin/discordgo"
)

var ForceSyncCommand = models.Command{
	Name:         "forcesync",
	Desc:         "Force syncs all slash commands globally or to a specific guild.",
	Aliases:      []string{"fsync"},
	SlashEnabled: true,
	Checks:       []func(*models.Context) error{checks.IsOwner}, // owner-only check
	SlashOptions: []*discordgo.ApplicationCommandOption{
		{
			Type:        discordgo.ApplicationCommandOptionString,
			Name:        "scope",
			Description: "Where to sync: 'global' or 'guild'",
			Required:    true,
			Choices: []*discordgo.ApplicationCommandOptionChoice{
				{Name: "Global", Value: "global"},
				{Name: "Guild", Value: "guild"},
			},
		},
		{
			Type:        discordgo.ApplicationCommandOptionString,
			Name:        "guild",
			Description: "The guild to sync (only used if scope is 'guild')",
			Required:    false,
			// Choices can be populated dynamically in interaction handler
		},
	},
	Callback: func(ctx *models.Context, args map[string]string) {
		// Slash-only check
		if ctx.Interaction == nil {
			ctx.Send("⚠️ This command can only be used as a slash command!")
			return
		}

		scope, ok := args["scope"]
		if !ok {
			ctx.Send("Please specify a scope: 'global' or 'guild'")
			return
		}

		switch scope {
		case "global":
			ctx.Send("⚡ Syncing all commands globally...")
			for _, cmd := range ctx.Client.Commands {
				if cmd.SlashEnabled {
					appCmd := &discordgo.ApplicationCommand{
						Name:        cmd.Name,
						Description: cmd.Desc,
						Options:     cmd.SlashOptions,
					}
					_, err := ctx.Client.Session.ApplicationCommandCreate(ctx.Client.Session.State.User.ID, "", appCmd)
					if err != nil {
						log.Printf("[SYNC] Failed to register %s globally: %v", cmd.Name, err)
					}
				}
			}
			ctx.Send("✅ Global sync complete!")

		case "guild":
			guildID, ok := args["guild"]
			if !ok || guildID == "" {
				ctx.Send("⚠️ You must select a guild to sync commands to.")
				return
			}

			ctx.Send(fmt.Sprintf("⚡ Syncing all commands to guild <@%s>...", guildID))
			for _, cmd := range ctx.Client.Commands {
				if cmd.SlashEnabled {
					appCmd := &discordgo.ApplicationCommand{
						Name:        cmd.Name,
						Description: cmd.Desc,
						Options:     cmd.SlashOptions,
					}
					_, err := ctx.Client.Session.ApplicationCommandCreate(ctx.Client.Session.State.User.ID, guildID, appCmd)
					if err != nil {
						log.Printf("[SYNC] Failed to register %s to guild %s: %v", cmd.Name, guildID, err)
					}
				}
			}
			ctx.Send("✅ Guild sync complete!")

		default:
			ctx.Send("Unknown scope. Use 'global' or 'guild'.")
		}
	},
}
