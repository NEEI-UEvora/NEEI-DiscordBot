package commands

import (
	"strings"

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
	replyEmbeds(e, discord.Embed{Description: msg, Color: color})
}

// replyWithText junta à resposta um segundo embed com o texto de um formulário, para quando os dois não cabem
// em 4096 caracteres. Os embeds de uma mensagem não podem passar de 6000 no total.
func replyWithText(e Interaction, color int, msg, title, text string) {
	replyEmbeds(e, discord.Embed{Description: msg, Color: color}, discord.Embed{Title: title, Description: codeBlock(text), Color: color})
}

// SubmittedText devolve o texto de um formulário num bloco de código, para a pessoa o copiar e não o perder
func SubmittedText(text string) string {
	return "\n\nO teu texto, para copiares e tentares de novo:\n" + codeBlock(text)
}

// codeBlock mostra o texto tal como foi escrito
func codeBlock(text string) string {
	// Três acentos graves no texto fechavam o bloco antes do fim
	return "```\n" + strings.ReplaceAll(text, "```", "'''") + "\n```"
}

func replyEmbeds(e Interaction, embeds ...discord.Embed) {
	content := ""
	_, err := e.Client().Rest.UpdateInteractionResponse(e.ApplicationID(), e.Token(), discord.MessageUpdate{
		Content:    &content,
		Embeds:     &embeds,
		Components: &[]discord.LayoutComponent{},
	})
	if err != nil {
		log.Error().Err(err).Msg("Erro ao editar resposta deferida.")
	}
}
