package commands

import (
	"NEEI-DiscordBot/internal/config"
	"NEEI-DiscordBot/internal/moderation"
	"errors"
	"fmt"
	"strings"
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

// timeoutSuggestions são os tempos sugeridos ao preencher o comando
var timeoutSuggestions = []struct {
	value    string
	duration time.Duration
}{
	{"10m", 10 * time.Minute},
	{"1h", time.Hour},
	{"1d", 24 * time.Hour},
	{"7d", 7 * 24 * time.Hour},
	{"28d", 28 * 24 * time.Hour},
}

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
						Required: true, Autocomplete: true,
					},
					discord.ApplicationCommandOptionString{
						Name: "razao", Description: "Razão do timeout, enviada também ao membro",
						MaxLength: omit.Ptr(maxAuditReason),
					},
				},
			},
			Handler:       makeTimeoutHandler(cfg),
			Autocomplete:  timeoutAutocomplete,
			RequiredRoles: timeoutRoles(cfg),
			Cooldown:      3 * time.Second,
			Ephemeral:     true,
		}
	})
}

// timeoutRoles são os cargos que podem pôr e retirar timeouts
func timeoutRoles(cfg *config.Config) []string {
	return []string{cfg.RoleDev, cfg.RoleDirecao, cfg.RolePresiDeptec, cfg.RoleApoio}
}

// timeoutAutocomplete sugere o tempo escrito, se for válido, e os tempos mais comuns que lhe correspondam
func timeoutAutocomplete(e *events.AutocompleteInteractionCreate) {
	typed := strings.ToLower(strings.TrimSpace(e.Data.String("tempo")))
	choices := []discord.AutocompleteChoice{}

	// O Discord não aceita valores com mais de 100 caracteres
	typedDuration, err := moderation.ParseDuration(typed, time.Second, maxTimeout)
	if err == nil && len(typed) <= 100 {
		choices = append(choices, discord.AutocompleteChoiceString{Name: moderation.FormatDuration(typedDuration), Value: typed})
	}

	for _, suggestion := range timeoutSuggestions {
		name := moderation.FormatDuration(suggestion.duration)
		matches := strings.HasPrefix(suggestion.value, typed) || strings.Contains(name, typed)
		if matches && suggestion.duration != typedDuration {
			choices = append(choices, discord.AutocompleteChoiceString{Name: name, Value: suggestion.value})
		}
	}

	if err := e.AutocompleteResult(choices); err != nil {
		log.Error().Err(err).Str("component", "commandTimeout").Msg("Erro ao sugerir tempos.")
	}
}

// makeTimeoutHandler retorna o handler para o comando timeout
func makeTimeoutHandler(cfg *config.Config) func(*events.ApplicationCommandInteractionCreate) {
	return func(e *events.ApplicationCommandInteractionCreate) {

		// Criamos um logger para o comando
		logger := log.With().Str("component", "commandTimeout").Logger()

		// Recuperamos os dados do comando
		data := e.SlashCommandInteractionData()
		targetUser := data.User("membro")
		durationStr := data.String("tempo")

		if targetUser.ID == e.User().ID {
			ReplyWarning(e, "Não te podes silenciar a ti próprio.")
			return
		}

		// Damos parse no tempo
		duration, err := moderation.ParseDuration(durationStr, time.Second, maxTimeout)
		if errors.Is(err, moderation.ErrDurationRange) {
			ReplyWarning(e, "O timeout tem de estar entre 1 segundo e 28 dias.")
			return
		}
		if err != nil {
			ReplyWarning(e, "Formato de tempo inválido (e.g 20s, 15m, 1h, 7d).")
			return
		}

		// Verificamos se o membro está no servidor e abaixo de quem usou o comando
		target, ok := data.OptMember("membro")
		if !ok {
			ReplyWarning(e, msgNotInServer)
			return
		}
		if target.Permissions.Has(discord.PermissionAdministrator) {
			ReplyWarning(e, "O Discord não permite silenciar administradores.")
			return
		}
		if msg := CheckRank(e, target.Member); msg != "" {
			ReplyWarning(e, msg)
			return
		}

		// Aplicamos o timeout
		until := time.Now().Add(duration).Unix()
		err = Case{
			GuildID: *e.GuildID(), Target: targetUser, Moderator: e.User(),
			Reason: strings.TrimSpace(data.String("razao")), Duration: duration,
		}.Timeout(e.Client(), cfg)
		if err != nil {
			logger.Error().Err(err).Str("id", targetUser.ID.String()).Msg("Erro ao colocar o membro em timeout.")
			ReplyError(e, ModerationError(err, "ERRO: Falha ao colocar o membro em timeout."))
			return
		}

		ReplySuccess(e, fmt.Sprintf("**%s** está em timeout até <t:%d:f> (<t:%d:R>).", targetUser.Username, until, until))
		logger.Info().Str("id", targetUser.ID.String()).Str("moderador", e.User().Username).Msg(targetUser.Username + " colocado em timeout por " + durationStr + ".")
	}
}

// ApplyTimeout silencia um membro sem o avisar nem registar a ação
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
