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
				Name:        "echo",
				Description: "Repete o que é inserido",
				Options: []discord.ApplicationCommandOption{
					discord.ApplicationCommandOptionString{
						Name: "texto", Description: "Texto a ser repetido",
						Required: true,
					},
				},
			},
			Handler:       echoHandler,
			RequiredRoles: []string{cfg.RoleDev, cfg.RoleDirecao, cfg.RolePresiDeptec, cfg.RoleVicePresiDeptec},
			Cooldown:      5 * time.Second,
			Ephemeral:     true,
		}
	})
}

// echoHandler contém a lógica do comando
func echoHandler(e *events.ApplicationCommandInteractionCreate) {

	// Guardamos a mensagem para o bot enviar
	msg := e.SlashCommandInteractionData().String("texto")
	if sendEcho(msg, e) != nil {
		EditDeferredResponse(e, "ERRO: Falha ao enviar mensagem.")
		return
	}
	EditDeferredResponse(e, "Mensagem enviada com sucesso.")

}

func sendEcho(msg string, e *events.ApplicationCommandInteractionCreate) error {

	_, err := e.Client().Rest.CreateMessage(e.Channel().ID(), discord.MessageCreate{Content: msg})
	return err
}
