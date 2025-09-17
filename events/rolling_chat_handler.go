// events/rolling_chat_handler.go
package events

import (
	"fmt"
	"time"

	"discordbot/models"
	"discordbot/storage"

	"github.com/bwmarrin/discordgo"
)

// ChannelConfig mirrors the DB structure
type ChannelConfig struct {
	Enabled bool
	Limit   int
}

// getChannelConfig fetches a channel config from storage.DB
func getChannelConfig(db *storage.DB, gid, cid string) (*ChannelConfig, error) {
	row := db.QueryRow(
		`SELECT enabled, limit_messages FROM channel_config
		 WHERE guild_id=? AND channel_id=?`,
		gid, cid,
	)

	var cfg ChannelConfig
	if err := row.Scan(&cfg.Enabled, &cfg.Limit); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// DB instance (set this at startup)
var DBInstance *storage.DB

// ---------- Event handler ----------
var RollingChatHandler = models.Event{
	Name: "MESSAGE_CREATE",
	Callback: func(s *discordgo.Session, i interface{}) {
		if DBInstance == nil {
			fmt.Println("[rolling] DBInstance not set")
			return
		}

		m, ok := i.(*discordgo.MessageCreate)
		if !ok || m.Author.Bot || m.GuildID == "" {
			return
		}

		cfg, err := getChannelConfig(DBInstance, m.GuildID, m.ChannelID)
		if err != nil || cfg == nil || !cfg.Enabled || cfg.Limit <= 0 {
			return
		}

		// fetch history
		msgs, err := s.ChannelMessages(m.ChannelID, cfg.Limit*2, "", "", "")
		if err != nil {
			fmt.Println("[rolling] fetch history failed:", err)
			return
		}

		// pinned messages
		pins, _ := s.ChannelMessagesPinned(m.ChannelID)
		pinnedIDs := map[string]bool{}
		for _, p := range pins {
			pinnedIDs[p.ID] = true
		}

		// filter out pins
		nonPins := []*discordgo.Message{}
		for _, mm := range msgs {
			if !pinnedIDs[mm.ID] {
				nonPins = append(nonPins, mm)
			}
		}

		// if over limit, delete oldest
		if len(nonPins) > cfg.Limit {
			toDelete := nonPins[:len(nonPins)-cfg.Limit]
			threshold := time.Now().Add(-14 * 24 * time.Hour)

			bulk := []string{}
			for _, mm := range toDelete {
				if mm.Timestamp.After(threshold) {
					bulk = append(bulk, mm.ID)
				} else {
					_ = s.ChannelMessageDelete(m.ChannelID, mm.ID)
				}
			}

			if len(bulk) >= 2 {
				_ = s.ChannelMessagesBulkDelete(m.ChannelID, bulk)
			} else if len(bulk) == 1 {
				_ = s.ChannelMessageDelete(m.ChannelID, bulk[0])
			}
		}
	},
}
