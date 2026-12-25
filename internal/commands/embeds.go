package commands

import (
	"github.com/disgoorg/disgo/discord"
	"github.com/rs/zerolog/log"
)

// Cores dos embeds do bot
const (
	ColorDefault = 0xffffff
	ColorSuccess = 0x2ecc71
	ColorWarning = 0xf1c40f
	ColorError   = 0xe74c3c
)

// Footer é o rodapé das mensagens que o bot publica nos canais
func Footer() *discord.EmbedFooter {
	return &discord.EmbedFooter{
		Text:    "Núcleo de Estudantes de Engenharia Informática",
		IconURL: "https://www.cm-evora.pt/wp-content/uploads/2021/09/NEEI.jpg",
	}
}

// ReplySuccess mostra um resultado positivo na resposta já deferida
func ReplySuccess(e Interaction, msg string) { replyEmbed(e, ColorSuccess, msg) }

// ReplyWarning mostra uma recusa ou um aviso na resposta já deferida
func ReplyWarning(e Interaction, msg string) { replyEmbed(e, ColorWarning, msg) }

// ReplyError mostra um erro na resposta já deferida
func ReplyError(e Interaction, msg string) { replyEmbed(e, ColorError, msg) }

// replyEmbed substitui tudo o que a resposta tinha, incluindo os botões
func replyEmbed(e Interaction, color int, msg string) {
	content := ""
	_, err := e.Client().Rest.UpdateInteractionResponse(e.ApplicationID(), e.Token(), discord.MessageUpdate{
		Content:    &content,
		Embeds:     &[]discord.Embed{{Description: msg, Color: color}},
		Components: &[]discord.LayoutComponent{},
	})
	if err != nil {
		log.Error().Err(err).Msg("Erro ao editar resposta deferida.")
	}
}
