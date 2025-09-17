package events

import "discordbot/models"

var AllEvents = map[string]models.Event{
	RollingChatHandler.Name: RollingChatHandler,
}
