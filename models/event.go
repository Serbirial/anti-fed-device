package models

import "github.com/bwmarrin/discordgo"

type Event struct {
	Name     string
	Callback func(s *discordgo.Session, i interface{})
}
