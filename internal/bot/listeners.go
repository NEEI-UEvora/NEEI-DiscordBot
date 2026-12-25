package bot

import (
	"NEEI-DiscordBot/internal/commands"
	"NEEI-DiscordBot/internal/config"
	"time"

	"github.com/disgoorg/disgo/events"
	"github.com/rs/zerolog/log"
)

// messageCreateHandler só recebe mensagens de servidores, os DMs têm outro evento
func messageCreateHandler(cfg *config.Config) func(e *events.GuildMessageCreate) {
	return func(e *events.GuildMessageCreate) {
		author := e.Message.Author

		// Ignora mensagens de bots, incluindo as do próprio bot
		if author.Bot {
			return
		}

		// Ignora mensagens sem membro, como as dos webhooks
		if e.Message.Member == nil {
			return
		}

		// Ignora mensagens de users com roles especificas
		for _, roleID := range e.Message.Member.RoleIDs {
			if roleID.String() == cfg.RoleNEEI {
				return
			}
		}

		// Verifica se a mensagem foi enviada no canal proibido
		if e.ChannelID.String() == cfg.MuteChannelID {
			// Aplica o timeout ao autor da mensagem
			// ATENÇÃO: NO ENV AutoMuteDuration DEVE SER ESCRITO PARA MINUTOS
			err := commands.ApplyTimeout(e.Client(), e.GuildID, author.ID, time.Duration(cfg.AutoMuteDuration)*time.Minute)
			if err != nil {
				log.Error().Err(err).Str("component", "messageCreateHandler").Str("id", author.ID.String()).Msg("Erro ao aplicar timeout.")
			} else {
				log.Info().Str("user", author.Username).Str("id", author.ID.String()).Msgf("Utilizador recebeu timeout de %d minutos por enviar mensagem no canal proibido.", cfg.AutoMuteDuration)
			}

			// Apagamos a mensagem mesmo que o timeout falhe
			err = e.Client().Rest.DeleteMessage(e.ChannelID, e.MessageID)
			if err != nil {
				log.Error().Err(err).Str("component", "messageCreateHandler").Str("id", author.ID.String()).Msg("Erro ao apagar mensagem.")
			} else {
				log.Info().Str("user", author.Username).Str("id", author.ID.String()).Msg("Mensagem apagada com sucesso.")
			}
		}
	}
}
