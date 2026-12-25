package commands

import (
	"NEEI-DiscordBot/internal/config"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
)

func init() {
	AddCommand(func(cfg *config.Config) BotCommand {
		return BotCommand{

			Definition: discord.SlashCommandCreate{
				Name:        "kick",
				Description: "Expulsa um user especifico",
				Options: []discord.ApplicationCommandOption{
					discord.ApplicationCommandOptionUser{
						Name: "membro", Description: "Membro a ser expulso",
						Required: true,
					},
				},
			},

			Handler:       kickHandler,
			RequiredRoles: []string{cfg.RoleDev, cfg.RoleDirecao, cfg.RolePresiApe, cfg.RolePresiDeptec},
			Cooldown:      5 * time.Second,
			Ephemeral:     true,
		}
	})
}

// kickHandler contém a lógica do comando
func kickHandler(e *events.ApplicationCommandInteractionCreate) {

	// Detetamos o user a ser expulso nas options
	user := e.SlashCommandInteractionData().User("membro")

	// Verifica se o ID de user a sere expulso é o mesmo do User que invocou a interação
	if user.ID == e.User().ID {
		EditDeferredResponse(e, "Não te podes expulsar a ti próprio.")
		return
	}

	// Execução comando
	err := e.Client().Rest.RemoveMember(*e.GuildID(), user.ID)
	if err != nil {
		EditDeferredResponse(e, "ERRO: Falha ao expulsar membro.")
		return
	}

	EditDeferredResponse(e, "Membro expulso com sucesso.")
}
