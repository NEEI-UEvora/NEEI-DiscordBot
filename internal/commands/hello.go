package commands

import (
	"NEEI-DiscordBot/internal/config"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
)

// Automaticamente registamos o comando e especificamos os dados e restrições
func init() {
	AddCommand(func(cfg *config.Config) BotCommand {
		return BotCommand{

			Definition: discord.SlashCommandCreate{
				Name:        "hello",
				Description: "Retorna 'Hello World!'",
				Options:     []discord.ApplicationCommandOption{},
			},
			Handler:       helloHandler,
			RequiredRoles: []string{cfg.RoleDev, cfg.RoleDirecao},
			Cooldown:      0 * time.Second,
			Ephemeral:     false,
		}
	})
}

// helloHandler contém a lógica do comando
func helloHandler(e *events.ApplicationCommandInteractionCreate) {
	EditDeferredResponse(e, "Hello World!")
}
