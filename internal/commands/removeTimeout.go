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
				Name:        "retirar-timeout",
				Description: "Retira o timeout de um membro",
				Options: []discord.ApplicationCommandOption{
					discord.ApplicationCommandOptionUser{
						Name: "membro", Description: "Membro a quem retirar o timeout",
						Required: true,
					},
					discord.ApplicationCommandOptionString{
						Name: "razao", Description: "Razão para retirar o timeout",
						MaxLength: omit.Ptr(maxAuditReason),
					},
				},
			},
			Handler:       makeRemoveTimeoutHandler(cfg),
			RequiredRoles: timeoutRoles(cfg),
			Cooldown:      3 * time.Second,
			Ephemeral:     true,
		}
	})
}

// makeRemoveTimeoutHandler retorna o handler para o comando retirar-timeout
func makeRemoveTimeoutHandler(cfg *config.Config) func(*events.ApplicationCommandInteractionCreate) {
	return func(e *events.ApplicationCommandInteractionCreate) {
		data := e.SlashCommandInteractionData()
		user := data.User("membro")

		target, ok := data.OptMember("membro")
		if !ok {
			ReplyWarning(e, msgNotInServer)
			return
		}

		// O Discord mantém a data de um timeout que já acabou
		until := target.CommunicationDisabledUntil
		if until == nil || until.Before(time.Now()) {
			ReplyWarning(e, "Esse membro não está em timeout.")
			return
		}
		if msg := CheckRank(e, target.Member); msg != "" {
			ReplyWarning(e, msg)
			return
		}

		err := Case{
			GuildID: *e.GuildID(), Target: user, Moderator: e.User(),
			Reason: strings.TrimSpace(data.String("razao")),
		}.RemoveTimeout(e.Client(), cfg)
		if err != nil {
			log.Error().Err(err).Str("component", "commandRemoveTimeout").Str("id", user.ID.String()).Msg("Erro ao retirar o timeout do membro.")
			ReplyError(e, ModerationError(err, "ERRO: Falha ao retirar o timeout do membro."))
			return
		}

		ReplySuccess(e, "O timeout de **"+user.Username+"** foi retirado.")
		log.Info().Str("component", "commandRemoveTimeout").Str("id", user.ID.String()).Str("moderador", e.User().Username).Msg("Timeout retirado.")
	}
}
