package commands

import (
	"NEEI-DiscordBot/internal/config"
	"time"

	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/omit"
	"github.com/disgoorg/snowflake/v2"
	"github.com/rs/zerolog/log"
)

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
						Name: "tempo", Description: "Duração (e.g 1h, 15m, 20s) do timeout",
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
	duration, err := time.ParseDuration(durationStr)
	if err != nil {
		EditDeferredResponse(e, "ERRO: Formato de tempo inválido (e.g 1h, 15m, 20s).")
		logger.Error().Err(err).Str("component", "commandTimeout").Msg("Erro ao formatar tempo.")
		return
	}

	// Verificamos se é maior do que o limite do discord (>24d)
	// https://discordjs.guide/legacy/popular-topics/faq
	if duration.Hours() > 24*28 {
		EditDeferredResponse(e, "ERRO: Não é possível colocar um timeout maior que 28 dias.")
		logger.Warn().Msg("Tentativa de timeout muito grande.")
		return
	}

	// Aplicamos o timeout usando a função dedicada
	err = ApplyTimeout(e.Client(), *e.GuildID(), targetUser.ID, duration)
	if err != nil {
		EditDeferredResponse(e, "ERRO: Falha ao colocar o membro em timeout.")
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
