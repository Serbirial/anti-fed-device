package models

import (
	"discordbot/storage"
	"log"
	"strings"

	"github.com/bwmarrin/discordgo"
)

const (
	Intents = discordgo.IntentsGuilds |

		discordgo.IntentsDirectMessages |
		discordgo.IntentsGuildBans |
		discordgo.IntentsGuildEmojis |
		discordgo.IntentsGuildIntegrations |
		discordgo.IntentsGuildInvites |
		discordgo.IntentsGuildMembers |
		discordgo.IntentsGuildMessageReactions |
		discordgo.IntentsGuildMessages |
		discordgo.IntentsGuildPresences |
		discordgo.IntentsGuildVoiceStates
)

type DiscordBot struct {
	Session *discordgo.Session
	DB      *storage.DB

	Token    string
	Owners   []int
	Prefix   string
	Commands map[string]Command
}

func (bot *DiscordBot) matchArgsToCommand(ctx *Context, argsRaw string) map[string]string {

	// Maybe use SplitAfterN
	var argsSplit = strings.SplitN(argsRaw, " ", len(ctx.CurrentCommand.Args)+1)
	var args map[string]string = make(map[string]string)

	if len(argsSplit) == 1 { // There are no args
		return args
	}

	var i int = 1

	for argName := range ctx.CurrentCommand.Args {
		args[argName] = argsSplit[i]
		i++
	}

	return args
}

func (bot *DiscordBot) ProcessMessage(session *discordgo.Session, message *discordgo.MessageCreate) {
	if message.Author.ID == session.State.User.ID {
		return
	}

	if strings.HasPrefix(message.Content, bot.Prefix) {
		words := strings.Fields(message.Content)
		commandName, ok := strings.CutPrefix(words[0], bot.Prefix)
		if !ok {
			return
		}

		command, exists := bot.Commands[commandName]
		if !exists {
			return
		}

		_, argsRaw, _ := strings.Cut(message.Content, commandName)

		// Prepare context
		ctx := &Context{
			Client:         bot,
			CurrentCommand: command,
			Author:         message.Author,
			ArgsRaw:        argsRaw,
			Args:           bot.matchArgsToCommand(nil, argsRaw), // legacy arg parsing
			ChannelID:      message.ChannelID,
			GuildID:        message.GuildID,
			Interaction:    nil, // prefix commands don’t have interactions
		}

		// Run checks
		for _, check := range command.Checks {
			if err := check(ctx); err != nil {
				ctx.Reply(err.Error())
				log.Printf("[BOT] Command check failed for %s: %v", command.Name, err)
				return
			}
		}

		// Run callback
		command.Callback(ctx, ctx.Args)
	}
}

func (bot *DiscordBot) AddCommands(commands map[string]Command) {
	for name, command := range commands {
		log.Println("[BOT] Adding command: " + name)
		bot.Commands[name] = command
	}
}

func (bot *DiscordBot) RegisterSlashCommands() {
	for _, cmd := range bot.Commands {
		if cmd.SlashEnabled {
			appCmd := &discordgo.ApplicationCommand{
				Name:        cmd.Name,
				Description: cmd.Desc,
				Options:     cmd.SlashOptions,
			}
			_, err := bot.Session.ApplicationCommandCreate(bot.Session.State.User.ID, "", appCmd)
			if err != nil {
				log.Printf("[BOT] Failed to register slash command %q: %v", cmd.Name, err)
			} else {
				log.Printf("[BOT] Registered slash command: %s", cmd.Name)
			}
		}
	}
}

func (bot *DiscordBot) ProcessInteraction(s *discordgo.Session, i *discordgo.InteractionCreate) {
	if i.Type != discordgo.InteractionApplicationCommand {
		return
	}

	cmd, exists := bot.Commands[i.ApplicationCommandData().Name]
	if !exists {
		return
	}

	args := make(map[string]string)
	for _, opt := range i.ApplicationCommandData().Options {
		args[opt.Name] = opt.StringValue()
	}

	ctx := &Context{
		Client:         bot,
		CurrentCommand: cmd,
		Author:         i.Member.User,
		Args:           args,
		ChannelID:      i.ChannelID,
		GuildID:        i.GuildID,
		Interaction:    i.Interaction,
	}

	// TODO run nsfw check

	// Run checks
	for _, check := range cmd.Checks {
		if err := check(ctx); err != nil {
			ctx.Reply(err.Error())
			return
		}
	}

	// Run callback
	cmd.Callback(ctx, args)
}

//
//func (bot DiscordBot) AddIntents(session *discordgo.Session) {
//	session.Identify.Intents = discordgo.IntentsGuildMessages
//}
