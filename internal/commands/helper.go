package commands

import (
	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"
	"github.com/rs/zerolog/log"
)

// Interaction é o que os comandos, os botões e os modals têm em comum para responder
type Interaction interface {
	Client() *bot.Client
	ApplicationID() snowflake.ID
	Token() string
	GuildID() *snowflake.ID
	Member() *discord.ResolvedMember
	User() discord.User
	CreateMessage(messageCreate discord.MessageCreate, opts ...rest.RequestOpt) error
	DeferCreateMessage(ephemeral bool, opts ...rest.RequestOpt) error
}

// SendEphemeral envia um ephemeral (generalizado)
func SendEphemeral(e Interaction, msg string) {
	err := e.CreateMessage(discord.MessageCreate{
		Content: msg,
		Flags:   discord.MessageFlagEphemeral,
	})
	if err != nil {
		log.Error().Err(err).Msg("Erro ao responder (Ephemeral).")
	}
}

// DeferResponse confirma imediatamente a interação para evitar expiração do token
func DeferResponse(e Interaction, ephemeral bool) error {
	err := e.DeferCreateMessage(ephemeral)
	if err != nil {
		log.Error().Err(err).Msg("Erro ao deferir resposta.")
	}

	return err
}

// EditDeferredResponse atualiza a resposta já deferida da interação
func EditDeferredResponse(e Interaction, msg string) {
	_, err := e.Client().Rest.UpdateInteractionResponse(e.ApplicationID(), e.Token(), discord.MessageUpdate{Content: &msg})
	if err != nil {
		log.Error().Err(err).Msg("Erro ao editar resposta deferida.")
	}
}
