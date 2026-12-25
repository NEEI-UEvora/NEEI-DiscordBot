package bot

import (
	"NEEI-DiscordBot/internal/commands"
	"NEEI-DiscordBot/internal/config"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/omit"
	"github.com/disgoorg/snowflake/v2"
	"github.com/rs/zerolog/log"
)

const (
	// maxTranscript é o número máximo de mensagens guardadas ao fechar um ticket
	maxTranscript = 1000

	// messagesPage é o máximo de mensagens que o Discord devolve em cada pedido
	messagesPage = 100
)

// errNoMessageContent indica que o Discord esconde do bot o texto das mensagens
var errNoMessageContent = errors.New("a opção Message Content Intent está desligada")

// closingTickets tem os canais que estão a ser fechados, para duas pessoas não guardarem duas cópias
var closingTickets sync.Map

// confirmCloseTicket pergunta se é mesmo para fechar, porque o canal é apagado
func confirmCloseTicket(e *events.ComponentInteractionCreate, cfg *config.Config, _ string) {
	msg := "Tens a certeza de que queres fechar este ticket? O canal vai ser apagado."
	if cfg.TicketLogChannelID != "" {
		msg += " A equipa fica com uma cópia da conversa."
	}
	err := e.CreateMessage(discord.MessageCreate{
		Embeds: []discord.Embed{{Description: msg, Color: commands.ColorWarning}},
		Components: []discord.LayoutComponent{
			discord.NewActionRow(discord.NewDangerButton("Fechar Ticket", "ticketCloseConfirm"), commands.CancelButton()),
		},
		Flags: discord.MessageFlagEphemeral,
	})
	if err != nil {
		log.Error().Err(err).Msg("Erro ao pedir confirmação para fechar ticket.")
	}
}

// closeTicket guarda uma cópia do ticket, se houver canal para isso, e apaga-o
func closeTicket(e *events.ComponentInteractionCreate, cfg *config.Config, _ string) {
	if err := e.DeferUpdateMessage(); err != nil {
		log.Error().Err(err).Msg("Erro ao confirmar o fecho do ticket.")
		return
	}

	client, channelID := e.Client(), e.Channel().ID()
	logger := log.With().Str("component", "closeTicket").Str("channel_id", channelID.String()).Logger()

	if _, closing := closingTickets.LoadOrStore(channelID, true); closing {
		commands.ReplyWarning(e, "Este ticket já está a ser fechado.")
		return
	}
	defer closingTickets.Delete(channelID)

	channel, err := client.Rest.GetChannel(channelID)
	if rest.IsJSONErrorCode(err, rest.JSONErrorCodeUnknownChannel) {
		logger.Info().Msg("O ticket já tinha sido fechado.")
		return
	}
	if err != nil {
		logger.Error().Err(err).Msg("Erro ao obter o canal do ticket.")
		commands.ReplyError(e, "Não consegui ler este canal, por isso não o apaguei. Tenta novamente.")
		return
	}

	ticket, ok := channel.(discord.GuildMessageChannel)
	if !ok || !isTicket(ticket) {
		logger.Warn().Msg("Tentativa de fechar um canal que não é um ticket.")
		commands.ReplyError(e, "Este canal não é um ticket, por isso não o apaguei.")
		return
	}

	if cfg.TicketLogChannelID != "" {
		if err := saveTranscript(client, cfg, ticket, e.User()); err != nil {
			logger.Error().Err(err).Msg("Erro ao guardar a cópia do ticket. O canal não foi apagado.")
			msg := "Não consegui guardar a cópia da conversa, por isso o ticket não foi apagado. Tenta novamente ou fala com a equipa."
			if errors.Is(err, errNoMessageContent) {
				msg = "O bot não consegue ler o texto das mensagens, por isso o ticket não foi apagado. A equipa tem de ativar a opção Message Content Intent."
			}
			commands.ReplyError(e, msg)
			return
		}
	}

	if err := client.Rest.DeleteChannel(channelID); err != nil {
		logger.Error().Err(err).Msg("Erro ao fechar ticket.")
		commands.ReplyError(e, "Não consegui apagar o canal. Verifica se o bot tem a permissão Gerir Canais e tenta novamente.")
		return
	}
	logger.Info().Str("user", e.User().Username).Msg("Ticket fechado.")
}

// isTicket indica se o canal foi criado para um ticket, pelo tópico escrito pelo bot ou pelo nome
func isTicket(channel discord.GuildMessageChannel) bool {
	_, hasOwner := ticketOwner(channel)
	return hasOwner || strings.HasPrefix(channel.Name(), "ticket-")
}

// ticketOwner devolve quem abriu o ticket, se o tópico ainda for o escrito pelo bot
func ticketOwner(channel discord.GuildMessageChannel) (snowflake.ID, bool) {
	if channel.Topic() == nil {
		return 0, false
	}
	id, ok := strings.CutPrefix(*channel.Topic(), ticketTopicPrefix)
	if !ok {
		return 0, false
	}
	userID, err := snowflake.Parse(id)
	return userID, err == nil
}

// saveTranscript publica no canal da equipa um resumo do ticket e um ficheiro com a conversa
func saveTranscript(client *bot.Client, cfg *config.Config, ticket discord.GuildMessageChannel, closedBy discord.User) error {
	messages, cut, err := ticketMessages(client, ticket.ID())
	if err != nil {
		return err
	}
	if err := checkMessageContent(client, messages); err != nil {
		return err
	}

	openedBy := "Desconhecido"
	if owner, ok := ticketOwner(ticket); ok {
		openedBy = discord.UserMention(owner)
	}
	count := fmt.Sprint(len(messages))
	if cut {
		count = fmt.Sprintf("Mais de %d. O ficheiro só tem as %d mais recentes.", maxTranscript, maxTranscript)
	}
	now := time.Now()

	return commands.SendLog(client, cfg.TicketLogChannelID, discord.MessageCreate{
		Embeds: []discord.Embed{{
			Title: "Ticket fechado: " + ticket.Name(),
			Color: commands.ColorDefault,
			Fields: []discord.EmbedField{
				{Name: "Aberto por", Value: openedBy, Inline: omit.Ptr(true)},
				{Name: "Fechado por", Value: fmt.Sprintf("%s (%s)", closedBy.Mention(), closedBy.Username), Inline: omit.Ptr(true)},
				{Name: "Mensagens", Value: count},
				{Name: "Aberto em", Value: fmt.Sprintf("<t:%d:f>", ticket.ID().Time().Unix()), Inline: omit.Ptr(true)},
				{Name: "Fechado em", Value: fmt.Sprintf("<t:%d:f>", now.Unix()), Inline: omit.Ptr(true)},
			},
		}},
		Files: []*discord.File{
			discord.NewFile("ticket-"+ticket.ID().String()+".txt", "", strings.NewReader(transcript(ticket.Name(), messages, cut))),
		},
	})
}

// ticketMessages lê as mensagens mais recentes do canal, por ordem cronológica, e indica se ficaram algumas de fora
func ticketMessages(client *bot.Client, channelID snowflake.ID) (messages []discord.Message, cut bool, err error) {
	var before snowflake.ID
	for len(messages) <= maxTranscript {
		page, err := client.Rest.GetMessages(channelID, 0, before, 0, messagesPage)
		if err != nil {
			return nil, false, err
		}
		messages = append(messages, page...)
		if len(page) < messagesPage {
			break
		}
		before = page[len(page)-1].ID
	}

	if len(messages) > maxTranscript {
		messages, cut = messages[:maxTranscript], true
	}
	// O Discord devolve primeiro as mais recentes
	slices.Reverse(messages)
	return messages, cut, nil
}

// checkMessageContent evita apagar um ticket com uma cópia sem texto. Sem acesso ao conteúdo das mensagens,
// o Discord não devolve um erro, envia-as vazias.
func checkMessageContent(client *bot.Client, messages []discord.Message) error {
	empty := slices.ContainsFunc(messages, func(m discord.Message) bool {
		return !m.Author.Bot && !m.Type.System() && len(messageLines(m)) == 0
	})
	if !empty {
		return nil
	}

	application, err := client.Rest.GetCurrentApplication()
	if err != nil {
		return err
	}
	if application.Flags.Has(discord.ApplicationFlagGatewayMessageContent) ||
		application.Flags.Has(discord.ApplicationFlagGatewayMessageContentLimited) {
		return nil
	}
	return errNoMessageContent
}

// transcript escreve as mensagens em texto simples
func transcript(name string, messages []discord.Message, cut bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Conversa do canal %s (horas em UTC)\n", name)
	if cut {
		fmt.Fprintf(&b, "Só estão aqui as %d mensagens mais recentes. As anteriores não foram guardadas.\n", maxTranscript)
	}

	for _, m := range messages {
		fmt.Fprintf(&b, "\n[%s] %s (%s)\n", m.CreatedAt.UTC().Format("2006-01-02 15:04:05"), m.Author.Username, m.Author.ID)
		lines := messageLines(m)
		if len(lines) == 0 {
			lines = []string{"[mensagem sem texto]"}
		}
		b.WriteString(strings.Join(lines, "\n") + "\n")
	}
	return b.String()
}

// messageLines devolve tudo o que uma mensagem tem e que se consegue guardar em texto
func messageLines(m discord.Message) []string {
	content := m.Content
	for _, user := range m.Mentions {
		content = strings.ReplaceAll(content, user.Mention(), "@"+user.Username)
	}

	lines := contentLines(content, m.Embeds, m.StickerItems, m.Attachments)
	for _, forwarded := range m.MessageSnapshots {
		f := forwarded.Message
		if forward := contentLines(f.Content, f.Embeds, f.StickerItems, f.Attachments); len(forward) > 0 {
			lines = append(append(lines, "[mensagem reencaminhada]"), forward...)
		}
	}
	if m.Poll != nil && m.Poll.Question.Text != nil {
		lines = append(lines, "[sondagem] "+*m.Poll.Question.Text)
	}
	return lines
}

func contentLines(content string, embeds []discord.Embed, stickers []discord.MessageSticker, attachments []discord.Attachment) []string {
	lines := []string{content}
	for _, embed := range embeds {
		// O pedido inicial do ticket está num embed do bot
		lines = append(lines, embed.Title, embed.Description)
		for _, field := range embed.Fields {
			lines = append(lines, field.Name+": "+field.Value)
		}
	}
	for _, sticker := range stickers {
		lines = append(lines, "[autocolante] "+sticker.Name)
	}
	for _, attachment := range attachments {
		lines = append(lines, "[ficheiro] "+attachment.Filename+": "+attachment.URL)
	}
	return slices.DeleteFunc(lines, func(line string) bool { return line == "" })
}
