package commands

import (
	"NEEI-DiscordBot/internal/config"
	"NEEI-DiscordBot/internal/moderation"
	"errors"
	"time"

	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/omit"
	"github.com/disgoorg/snowflake/v2"
	"github.com/rs/zerolog/log"
)

// maxTimeout é o maior timeout que o Discord aceita
const maxTimeout = 28 * 24 * time.Hour

func init() {
	AddCommand(func(cfg *config.Config) BotCommand {
		return BotCommand{
			Definition: discord.SlashCommandCreate{
				Name:        "timeout",
				Description: "Coloca um membro em timeout",
				Options: []discord.ApplicationCommandOption{
					discord.ApplicationCommandOptionUser{
						Name: "membro", Description: "Membro a ser colocado em timeout",
						Required: true,
					},
					discord.ApplicationCommandOptionString{
						Name: "tempo", Description: "Duração do timeout (e.g 20s, 15m, 1h, 7d), até 28 dias",
						Required: true,
					},
				},
			},
			Handler:       timeoutHandler,
			RequiredRoles: []string{cfg.RoleDev, cfg.RoleDirecao, cfg.RolePresiDeptec, cfg.RoleApoio},
			Cooldown:      3 * time.Second,
			Ephemeral:     true,
		}
	})
}

// timeoutHandler contém a lógica do comando
func timeoutHandler(e *events.ApplicationCommandInteractionCreate) {

	// Criamos um logger para o comando
	logger := log.With().Str("component", "commandTimeout").Logger()

	// Recuperamos os dados do comando
	data := e.SlashCommandInteractionData()
	targetUser := data.User("membro")
	durationStr := data.String("tempo")

	// Damos parse no tempo
	duration, err := moderation.ParseDuration(durationStr, time.Second, maxTimeout)
	if errors.Is(err, moderation.ErrDurationRange) {
		EditDeferredResponse(e, "ERRO: O timeout tem de estar entre 1 segundo e 28 dias.")
		return
	}
	if err != nil {
		EditDeferredResponse(e, "ERRO: Formato de tempo inválido (e.g 20s, 15m, 1h, 7d).")
		return
	}

	// Verificamos se o membro está no servidor e abaixo de quem usou o comando
	target, ok := data.OptMember("membro")
	if !ok {
		EditDeferredResponse(e, msgNotInServer)
		return
	}
	if target.Permissions.Has(discord.PermissionAdministrator) {
		EditDeferredResponse(e, "O Discord não permite silenciar administradores.")
		return
	}
	if msg := CheckRank(e, target.Member); msg != "" {
		EditDeferredResponse(e, msg)
		return
	}

	// Aplicamos o timeout usando a função dedicada
	err = ApplyTimeout(e.Client(), *e.GuildID(), targetUser.ID, duration)
	if err != nil {
		EditDeferredResponse(e, ModerationError(err, "ERRO: Falha ao colocar o membro em timeout."))
		logger.Error().Err(err).Str("component", "commandTimeout").Msg("Erro ao colocar o membro em timeout.")
		return
	}

	// Enviamos uma mensagem ephemeral de sucesso
	EditDeferredResponse(e, "**"+targetUser.Username+"** colocado em timeout com sucesso.")
	logger.Info().Str("component", "commandTimeout").Msg(targetUser.Username + " colocado em timeout por " + durationStr + ".")

}

func ApplyTimeout(client *bot.Client, guildID, userID snowflake.ID, duration time.Duration) error {

	// Calculamos até quando o timeout deve ocorrer
	timeoutUntil := time.Now().Add(duration)

	// Editamos o user com UpdateMember
	_, err := client.Rest.UpdateMember(guildID, userID, discord.MemberUpdate{
		CommunicationDisabledUntil: omit.NewPtr(timeoutUntil),
	})
	if err != nil {
		return err
	}
	return nil
}
