package commands

import (
	"NEEI-DiscordBot/internal/config"
	"strings"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/snowflake/v2"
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

	mentions, err := echoMentions(e, msg)
	if err != nil {
		return err
	}
	_, err = e.Client().Rest.CreateMessage(e.Channel().ID(), discord.MessageCreate{
		Content:         msg,
		AllowedMentions: mentions,
	})
	return err
}

// echoMentions impede que o /echo mencione toda a gente ou um cargo em nome de quem não o pode fazer.
// Sem isto, contam as permissões do bot. Com nil, o disgo deixa passar todas as menções.
func echoMentions(e *events.ApplicationCommandInteractionCreate, msg string) (*discord.AllowedMentions, error) {
	author := e.Member().Permissions
	if author.Has(discord.PermissionAdministrator) || author.Has(discord.PermissionMentionEveryone) {
		return nil, nil
	}

	// Toda a gente pode mencionar os cargos marcados como mencionáveis
	mentionable := []snowflake.ID{}
	if strings.Contains(msg, "<@&") {
		roles, err := e.Client().Rest.GetRoles(*e.GuildID())
		if err != nil {
			return nil, err
		}
		for _, role := range roles {
			// O Discord só aceita 100 cargos, por isso enviamos apenas os que estão no texto
			if role.Mentionable && strings.Contains(msg, role.Mention()) {
				mentionable = append(mentionable, role.ID)
			}
		}
	}
	return &discord.AllowedMentions{
		Parse: []discord.AllowedMentionType{discord.AllowedMentionTypeUsers},
		Roles: mentionable,
		Users: []snowflake.ID{},
	}, nil
}
