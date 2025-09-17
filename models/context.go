package models

import (
	"discordbot/error"

	"github.com/bwmarrin/discordgo"
)

type Context struct {
	Client         *DiscordBot
	CurrentCommand Command
	Author         *discordgo.User
	ArgsRaw        string
	Args           map[string]string
	ChannelID      string
	GuildID        string

	Interaction *discordgo.Interaction // nil if prefix
}

func (ctx Context) Send(content string) *discordgo.Message {

	message, err := ctx.Client.Session.ChannelMessageSend(ctx.ChannelID, content)
	error.ErrorCheckPanic(err)
	return message
}

func (ctx Context) SendEmbed(embed *discordgo.MessageEmbed) *discordgo.Message {
	message, err := ctx.Client.Session.ChannelMessageSendEmbed(ctx.ChannelID, embed)
	error.ErrorCheckPanic(err)
	return message
}

func (ctx *Context) Reply(content string) {
	if ctx.Interaction != nil {
		ctx.Client.Session.InteractionRespond(ctx.Interaction, &discordgo.InteractionResponse{
			Type: discordgo.InteractionResponseChannelMessageWithSource,
			Data: &discordgo.InteractionResponseData{Content: content},
		})
	} else {
		ctx.Send(content)
	}
}
