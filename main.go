package main

// TODO:
// Make queue for downloads, which a goroutine reads from, downloads, and adds to queue all by itself to prevent any form of race horse

import (
	"encoding/json"
	"flag"
	"os"
	"os/signal"
	"syscall"
	"time"

	"discordbot/commands"
	"discordbot/error"
	"discordbot/events"
	"discordbot/storage"

	"discordbot/models"
	"discordbot/utils/fs"

	"log"
	"net/http"
	_ "net/http/pprof"

	"github.com/bwmarrin/discordgo"
)

// Define a struct to hold the CLI arguments
type CommandLineConfig struct {
	ConfigFile       string
	Standalone       bool
	BotTokenFilePath string
	BotPrefix        string

	StartProfiler bool
}

func parseFlags() CommandLineConfig {
	var cfg CommandLineConfig

	// Bind command-line flags to struct fields
	flag.StringVar(&cfg.ConfigFile, "config-file", "", "Path to a JSON file to load config values from (overrides other flags if present: see examples)")

	flag.StringVar(&cfg.BotTokenFilePath, "token", "token.txt", "Path to txt file containing the token. Defaults to `token.txt`.")
	flag.StringVar(&cfg.BotPrefix, "prefix", "a!", "The prefix the bot uses for commands. Defaults to `a!`.")

	flag.BoolVar(&cfg.StartProfiler, "profiler", false, "Flag that enables the profiler")

	// Parse the flags
	log.Println("[CLI] Parsing arguments.")
	flag.Parse()
	if cfg.ConfigFile != "" {
		log.Println("[CLI] Loading config from JSON file:", cfg.ConfigFile)
		data, err := os.ReadFile(cfg.ConfigFile)
		if err != nil {
			log.Fatalf("[CLI] Failed to read config file: %v", err)
		}
		var jsonCfg CommandLineConfig
		if err := json.Unmarshal(data, &jsonCfg); err != nil {
			log.Fatalf("[CLI] Failed to parse config file: %v", err)
		}
		cfg = jsonCfg
	}
	log.Println("[CLI] Bot Token File: " + cfg.BotTokenFilePath)

	log.Println("[CLI] Bot Prefix: " + cfg.BotPrefix)

	return cfg
}

var config = parseFlags()

func startProfiler() {
	log.Println("[PROFILER] Starting pprof server at :6060")
	log.Println("[PROFILER]", http.ListenAndServe("0.0.0.0:6060", nil))
}

func startBot() {
	var prefix = config.BotPrefix
	var owners = make([]int, 0)
	var token = fs.ReadFileWhole(config.BotTokenFilePath)
	var commandList = make(map[string]models.Command)

	// TODO Un-Hardcode this
	owners = append(owners, 1270040138948411442)
	//

	session, err := discordgo.New("Bot " + token)
	error.ErrorCheckPanic(err)
	db, err := storage.NewDB("data.json", 5*time.Second)
	error.ErrorCheckPanic(err)

	var Bot = models.DiscordBot{Session: session, DB: db, Token: token, Owners: owners, Prefix: prefix, Commands: commandList}
	Bot.AddCommands(commands.AllCommands)
	Bot.RegisterSlashCommands()

	session.Identify.Intents = models.Intents

	session.AddHandler(Bot.ProcessMessage)     // Prefix based commands
	session.AddHandler(Bot.ProcessInteraction) // Slash based commands

	// Load custom events
	for _, evt := range events.AllEvents {
		// Generic dispatcher — one global wrapper
		session.AddHandler(func(s *discordgo.Session, i interface{}) {
			evt.Callback(s, i)
		})
	}

	log.Println("[BOT] Starting...")

	err = session.Open()
	error.ErrorCheckPanic(err)

	// Attach ready handler that has access to this Bot instance
	session.AddHandler(func(s *discordgo.Session, i interface{}) {
		_, ok := i.(*discordgo.Ready)
		if !ok {
			return
		}

		log.Println("[READY] Bot is ready. Syncing slash commands...")

		for _, cmd := range Bot.Commands {
			if !cmd.SlashEnabled {
				continue
			}

			appCmd := &discordgo.ApplicationCommand{
				Name:        cmd.Name,
				Description: cmd.Desc,
				Options:     cmd.SlashOptions,
			}

			// Register globally
			if _, err := s.ApplicationCommandCreate(s.State.User.ID, "", appCmd); err != nil {
				log.Printf("[SYNC] Failed to register global slash command %q: %v", cmd.Name, err)
			} else {
				log.Printf("[SYNC] Registered global slash command: %s", cmd.Name)
			}

			// Register per guild immediately
			for _, g := range s.State.Guilds {
				if _, err := s.ApplicationCommandCreate(s.State.User.ID, g.ID, appCmd); err != nil {
					log.Printf("[SYNC] Failed to register slash command %q in guild %s: %v", cmd.Name, g.ID, err)
				} else {
					log.Printf("[SYNC] Registered slash command %s in guild %s", cmd.Name, g.ID)
				}
			}
		}

		log.Println("[READY] Slash command sync complete.")
	})

	sc := make(chan os.Signal, 1)
	signal.Notify(sc, syscall.SIGINT, syscall.SIGTERM, os.Interrupt)
	log.Println("[BOT] Started.")
	<-sc

	// Cleanly close down the Discord session.
	log.Println("[BOT] Closing...")
	session.Close()
	log.Println("[BOT] Closed.")
}

func main() {

	go startBot()

	sc := make(chan os.Signal, 1)
	signal.Notify(sc, syscall.SIGINT, syscall.SIGTERM, os.Interrupt)
	log.Println("[MAIN] Waiting for exit signal.")
	<-sc
}
