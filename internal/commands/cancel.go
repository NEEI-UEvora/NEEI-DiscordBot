package commands

import (
	"NEEI-DiscordBot/internal/config"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/rs/zerolog/log"
)

func init() {
	AddComponent("cancel", cancelHandler)
}

// CancelButton é o botão que desiste de uma confirmação ephemeral
func CancelButton() discord.ButtonComponent {
	return discord.NewSecondaryButton("Cancelar", "cancel")
}

// cancelHandler substitui a confirmação, para os botões dela desaparecerem
func cancelHandler(e *events.ComponentInteractionCreate, _ *config.Config, _ string) {
	content := ""
	err := e.UpdateMessage(discord.MessageUpdate{
		Content:    &content,
		Embeds:     &[]discord.Embed{{Description: "Cancelado.", Color: ColorDefault}},
		Components: &[]discord.LayoutComponent{},
	})
	if err != nil {
		log.Error().Err(err).Msg("Erro ao cancelar uma confirmação.")
	}
}
