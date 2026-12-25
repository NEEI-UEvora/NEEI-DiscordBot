package commands

import (
	"NEEI-DiscordBot/internal/config"
	"fmt"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/omit"
	"github.com/disgoorg/snowflake/v2"
	"github.com/rs/zerolog/log"
)

const (
	// maxClear é o máximo de mensagens que o Discord lê ou apaga num só pedido
	maxClear = 100
	// maxClearAge é a idade a partir da qual o Discord recusa o pedido inteiro. São 14 dias, com um minuto
	// de margem para as mensagens que os fazem enquanto o pedido não chega.
	maxClearAge = 14*24*time.Hour - time.Minute
)

func init() {
	AddCommand(func(cfg *config.Config) BotCommand {
		return BotCommand{
			Definition: discord.SlashCommandCreate{
				Name:        "limpar",
				Description: "Apaga as últimas mensagens deste canal",
				Options: []discord.ApplicationCommandOption{
					discord.ApplicationCommandOptionInt{
						Name: "quantidade", Description: "Quantas mensagens apagar, até 100. As que têm mais de 14 dias ficam",
						Required: true,
						MinValue: omit.Ptr(1),
						MaxValue: omit.Ptr(maxClear),
					},
				},
			},
			Handler:       func(e *events.ApplicationCommandInteractionCreate) { limparHandler(e, cfg) },
			RequiredRoles: timeoutRoles(cfg),
			Cooldown:      5 * time.Second,
			Ephemeral:     true,
		}
	})
}

// limparHandler apaga as últimas mensagens do canal onde o comando foi usado
func limparHandler(e *events.ApplicationCommandInteractionCreate, cfg *config.Config) {
	client := e.Client()
	channelID := e.Channel().ID()
	logger := log.With().Str("component", "commandLimpar").Str("channel", channelID.String()).Str("moderador", e.User().Username).Logger()

	// Só contam as mensagens anteriores ao comando, para não apagar o que alguém escreva entretanto
	quantity := e.SlashCommandInteractionData().Int("quantidade")
	messages, err := client.Rest.GetMessages(channelID, 0, e.ID(), 0, quantity)
	if err != nil {
		logger.Error().Err(err).Msg("Erro ao ler as mensagens a apagar.")
		ReplyError(e, clearError(err))
		return
	}
	if len(messages) == 0 {
		// Sem permissão para ler o histórico, o Discord devolve uma lista vazia em vez de um erro
		ReplyWarning(e, "Não encontrei mensagens para apagar. Se o canal não está vazio, o bot não tem permissão para ler o histórico.")
		return
	}

	// Uma só mensagem antiga, ou que não se possa apagar, fazia o Discord recusar todas
	var ids []snowflake.ID
	tooOld := 0
	oldest := time.Now().Add(-maxClearAge)
	for _, message := range messages {
		switch {
		case message.ID.Time().Before(oldest):
			tooOld++
		case message.Type.Deleteable():
			ids = append(ids, message.ID)
		}
	}
	if len(ids) == 0 {
		msg := "O Discord não permite apagar estas mensagens."
		if tooOld > 0 {
			msg = "Nenhuma mensagem foi apagada, porque o Discord não deixa os bots limpar mensagens com mais de 14 dias."
		}
		ReplyWarning(e, msg)
		return
	}

	if err := deleteMessages(e, channelID, ids); err != nil {
		logger.Error().Err(err).Msg("Erro ao apagar mensagens.")
		ReplyError(e, clearError(err))
		return
	}

	msg := "Foi apagada 1 mensagem."
	if len(ids) > 1 {
		msg = fmt.Sprintf("Foram apagadas %d mensagens.", len(ids))
	}
	if tooOld > 0 {
		msg += " As que têm mais de 14 dias ficaram, porque o Discord não deixa os bots limpá-las."
	}
	ReplySuccess(e, msg)
	logger.Info().Int("messages", len(ids)).Msg("Mensagens apagadas com o /limpar.")

	now := time.Now()
	_, _ = SendLog(client, cfg.LogChannelID, discord.MessageCreate{Embeds: []discord.Embed{{
		Title: "🧹 Mensagens apagadas",
		Color: ColorWarning,
		Fields: []discord.EmbedField{
			{Name: "Canal", Value: discord.ChannelMention(channelID), Inline: omit.Ptr(true)},
			{Name: "Moderador", Value: e.User().Mention(), Inline: omit.Ptr(true)},
			{Name: "Quantidade", Value: fmt.Sprint(len(ids)), Inline: omit.Ptr(true)},
		},
		Timestamp: &now,
	}}})
}

// deleteMessages apaga as mensagens num só pedido. O Discord só aceita duas ou mais no pedido conjunto.
func deleteMessages(e *events.ApplicationCommandInteractionCreate, channelID snowflake.ID, ids []snowflake.ID) error {
	reason := Case{Moderator: e.User(), Reason: "/limpar"}.auditReason()
	if len(ids) > 1 {
		return e.Client().Rest.BulkDeleteMessages(channelID, ids, reason)
	}
	err := e.Client().Rest.DeleteMessage(channelID, ids[0], reason)
	if rest.IsJSONErrorCode(err, rest.JSONErrorCodeUnknownMessage) {
		return nil // Alguém a apagou antes de nós
	}
	return err
}

// clearError explica porque é que nenhuma mensagem foi apagada
func clearError(err error) string {
	if rest.IsJSONErrorCode(err, rest.JSONErrorCodeLackPermissionsToPerformAction, rest.JSONErrorCodeMissingAccess) {
		return "Nenhuma mensagem foi apagada. O bot precisa de poder ver este canal, ler o histórico e gerir mensagens."
	}
	return "ERRO: Falha ao apagar as mensagens. Tenta novamente."
}
