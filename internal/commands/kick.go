package commands

import (
	"NEEI-DiscordBot/internal/config"
	"strings"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/omit"
	"github.com/rs/zerolog/log"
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
					discord.ApplicationCommandOptionString{
						Name: "razao", Description: "Razão da expulsão, enviada também ao membro",
						Required:  true,
						MaxLength: omit.Ptr(maxAuditReason),
					},
				},
			},

			Handler:       makeKickHandler(cfg),
			RequiredRoles: []string{cfg.RoleDev, cfg.RoleDirecao, cfg.RolePresiApe, cfg.RolePresiDeptec},
			Cooldown:      5 * time.Second,
			Ephemeral:     true,
		}
	})
}

// makeKickHandler retorna o handler para o comando kick
func makeKickHandler(cfg *config.Config) func(*events.ApplicationCommandInteractionCreate) {
	return func(e *events.ApplicationCommandInteractionCreate) {

		// Detetamos o user a ser expulso e a razão nas options
		data := e.SlashCommandInteractionData()
		user := data.User("membro")
		reason := strings.TrimSpace(data.String("razao"))

		// Verifica se o ID de user a ser expulso é o mesmo do User que invocou a interação
		if user.ID == e.User().ID {
			ReplyWarning(e, "Não te podes expulsar a ti próprio.")
			return
		}
		if reason == "" {
			ReplyWarning(e, "Não podes expulsar um membro sem razão.")
			return
		}

		// Verifica se o membro está no servidor e abaixo de quem invocou a interação
		target, ok := data.OptMember("membro")
		if !ok {
			ReplyWarning(e, msgNotInServer)
			return
		}
		if msg := CheckRank(e, target.Member); msg != "" {
			ReplyWarning(e, msg)
			return
		}

		// Execução comando
		err := Case{GuildID: *e.GuildID(), Target: user, Moderator: e.User(), Reason: reason}.Kick(e.Client(), cfg)
		if err != nil {
			log.Error().Err(err).Str("component", "commandKick").Str("id", user.ID.String()).Msg("Erro ao expulsar membro.")
			ReplyError(e, ModerationError(err, "ERRO: Falha ao expulsar membro."))
			return
		}

		ReplySuccess(e, "**"+user.Username+"** foi expulso com sucesso.")
		log.Info().Str("component", "commandKick").Str("id", user.ID.String()).Str("moderador", e.User().Username).Msg("Membro expulso.")
	}
}
