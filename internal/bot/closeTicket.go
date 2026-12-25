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

	// maxSupplements é o número de vezes que copiamos mensagens novas antes de desistir de fechar
	maxSupplements = 5

	// closeWithoutFiles é o argumento do botão que fecha o ticket mesmo que falhem ficheiros
	closeWithoutFiles = "sem-ficheiros"
)

// errStillWriting indica que não pararam de chegar mensagens enquanto o ticket era copiado
var errStillWriting = errors.New("continuam a chegar mensagens ao ticket")

// errNoMessageContent indica que o Discord esconde do bot o texto das mensagens
var errNoMessageContent = errors.New("a opção Message Content Intent está desligada")

// closingTickets tem os canais que estão a ser fechados, para duas pessoas não guardarem duas cópias
var closingTickets sync.Map

// confirmCloseTicket pergunta se é mesmo para fechar, porque o canal é apagado
func confirmCloseTicket(e *events.ComponentInteractionCreate, cfg *config.Config, _ string) {
	msg := "Tens a certeza de que queres fechar este ticket? O canal vai ser apagado."
	if cfg.TicketLogChannelID != "" {
		msg += fmt.Sprintf(" A equipa fica com uma cópia da conversa e dos ficheiros. Só são copiadas as %d mensagens mais recentes.", maxTranscript)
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
func closeTicket(e *events.ComponentInteractionCreate, cfg *config.Config, arg string) {
	// Copiar muitos ficheiros pode demorar, por isso mostramos que o bot está a trabalhar
	err := e.UpdateMessage(discord.MessageUpdate{
		Embeds:     &[]discord.Embed{{Description: "A fechar o ticket…", Color: commands.ColorDefault}},
		Components: &[]discord.LayoutComponent{},
	})
	if err != nil {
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
		failed, err := saveTicket(client, cfg, ticket, e.User(), arg == closeWithoutFiles)
		if err != nil {
			logger.Error().Err(err).Msg("Erro ao guardar a cópia do ticket. O canal não foi apagado.")
			msg := "Não consegui guardar a cópia da conversa, por isso o ticket não foi apagado. Tenta novamente ou fala com a equipa."
			switch {
			case errors.Is(err, errNoMessageContent):
				msg = "O bot não consegue ler o texto das mensagens, por isso o ticket não foi apagado. A equipa tem de ativar a opção Message Content Intent."
			case errors.Is(err, errStillWriting):
				msg = "Ainda há pessoas a escrever aqui, por isso o ticket não foi apagado. Tenta novamente quando a conversa acabar."
			}
			commands.ReplyError(e, msg)
			return
		}
		if len(failed) > 0 && arg != closeWithoutFiles {
			logger.Warn().Int("ficheiros", len(failed)).Msg("Há ficheiros por copiar. O canal não foi apagado.")
			askCloseWithoutFiles(e, failed)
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

// askCloseWithoutFiles mostra os ficheiros que falharam e deixa fechar o ticket sem eles
func askCloseWithoutFiles(e *events.ComponentInteractionCreate, failed []string) {
	_, err := e.Client().Rest.UpdateInteractionResponse(e.ApplicationID(), e.Token(), discord.MessageUpdate{
		Embeds: &[]discord.Embed{{
			Description: "O ticket não foi apagado, porque não consegui copiar estes ficheiros:\n" + fileList(failed) + "\n\nSe fechares sem eles, perdem-se.",
			Color:       commands.ColorWarning,
		}},
		Components: &[]discord.LayoutComponent{discord.NewActionRow(
			discord.NewDangerButton("Fechar sem os ficheiros", "ticketCloseConfirm:"+closeWithoutFiles), commands.CancelButton(),
		)},
	})
	if err != nil {
		log.Error().Err(err).Msg("Erro ao avisar dos ficheiros por copiar.")
	}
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

// ticketCopy é a cópia de um ticket para o canal da equipa
type ticketCopy struct {
	client     *bot.Client
	logChannel string
	ticket     discord.GuildMessageChannel
	force      bool // continuar mesmo que falhem ficheiros

	sent  []discord.Message // o que já foi publicado, para poder voltar atrás
	files int               // quantos ficheiros já foram numerados
}

// saveTicket copia a conversa e os ficheiros para o canal da equipa e devolve os ficheiros que falharam.
// Se o ticket não puder ser fechado, apaga o que copiou, para uma nova tentativa não repetir tudo.
func saveTicket(client *bot.Client, cfg *config.Config, ticket discord.GuildMessageChannel, closedBy discord.User, force bool) (failed []string, err error) {
	c := &ticketCopy{client: client, logChannel: cfg.TicketLogChannelID, ticket: ticket, force: force}
	failed, err = c.save(closedBy)
	if err != nil || (len(failed) > 0 && !force) {
		c.undo()
	}
	return failed, err
}

func (c *ticketCopy) save(closedBy discord.User) (failed []string, err error) {
	messages, cut, err := ticketMessages(c.client, c.ticket.ID())
	if err != nil {
		return nil, err
	}
	failed, err = c.add(messages, func(file *discord.File) discord.MessageCreate {
		return ticketSummary(c.ticket, closedBy, len(messages), cut, file)
	}, cut)
	if err != nil || (len(failed) > 0 && !c.force) {
		return failed, err
	}

	// Podem ter escrito enquanto copiávamos, e o que não for copiado perde-se
	last := c.ticket.ID()
	for range maxSupplements {
		if len(messages) > 0 {
			last = messages[len(messages)-1].ID
		}
		if messages, err = newerMessages(c.client, c.ticket.ID(), last); err != nil || len(messages) == 0 {
			return failed, err
		}
		more, err := c.add(messages, func(file *discord.File) discord.MessageCreate {
			return discord.MessageCreate{
				Content: "Mensagens enviadas enquanto o ticket `" + c.ticket.Name() + "` era fechado",
				Files:   []*discord.File{file},
			}
		}, false)
		failed = append(failed, more...)
		if err != nil || (len(failed) > 0 && !c.force) {
			return failed, err
		}
	}
	return failed, errStillWriting
}

// add publica estas mensagens e os ficheiros delas. O build recebe o ficheiro com a conversa.
func (c *ticketCopy) add(messages []discord.Message, build func(*discord.File) discord.MessageCreate, cut bool) (failed []string, err error) {
	if err := checkMessageContent(c.client, messages); err != nil {
		return nil, err
	}
	attachments := numberAttachments(messages, c.files+1)
	c.files += len(attachments)

	text := transcript(c.ticket.Name(), messages, cut)
	if err := c.post(build(discord.NewFile("ticket-"+c.ticket.ID().String()+".txt", "", strings.NewReader(text)))); err != nil {
		return nil, err
	}
	failed = c.copyFiles(attachments)
	if len(failed) > 0 && c.force {
		return failed, c.post(missingFilesNote(failed))
	}
	return failed, nil
}

// post publica no canal da equipa
func (c *ticketCopy) post(message discord.MessageCreate) error {
	sent, err := commands.SendLog(c.client, c.logChannel, message)
	if err == nil {
		c.sent = append(c.sent, *sent)
	}
	return err
}

// undo apaga o que foi publicado
func (c *ticketCopy) undo() {
	for _, message := range c.sent {
		if err := c.client.Rest.DeleteMessage(message.ChannelID, message.ID); err != nil {
			log.Error().Err(err).Str("component", "closeTicket").Msg("Erro ao apagar a cópia de um ticket que não foi fechado.")
		}
	}
}

// ticketSummary resume o ticket, com a conversa em anexo
func ticketSummary(ticket discord.GuildMessageChannel, closedBy discord.User, total int, cut bool, file *discord.File) discord.MessageCreate {
	openedBy := "Desconhecido"
	if owner, ok := ticketOwner(ticket); ok {
		openedBy = discord.UserMention(owner)
	}
	count := fmt.Sprint(total)
	if cut {
		count = fmt.Sprintf("Mais de %d. O ficheiro só tem as %d mais recentes.", maxTranscript, maxTranscript)
	}

	return discord.MessageCreate{
		Embeds: []discord.Embed{{
			Title: "Ticket fechado: " + ticket.Name(),
			Color: commands.ColorDefault,
			Fields: []discord.EmbedField{
				{Name: "Aberto por", Value: openedBy, Inline: omit.Ptr(true)},
				{Name: "Fechado por", Value: fmt.Sprintf("%s (%s)", closedBy.Mention(), closedBy.Username), Inline: omit.Ptr(true)},
				{Name: "Mensagens", Value: count},
				{Name: "Aberto em", Value: fmt.Sprintf("<t:%d:f>", ticket.ID().Time().Unix()), Inline: omit.Ptr(true)},
				{Name: "Fechado em", Value: fmt.Sprintf("<t:%d:f>", time.Now().Unix()), Inline: omit.Ptr(true)},
			},
		}},
		Files: []*discord.File{file},
	}
}

// newerMessages devolve até 100 mensagens posteriores a uma, por ordem cronológica
func newerMessages(client *bot.Client, channelID, last snowflake.ID) ([]discord.Message, error) {
	messages, err := client.Rest.GetMessages(channelID, 0, 0, last, messagesPage)
	if err != nil {
		return nil, err
	}
	messages = slices.DeleteFunc(messages, func(m discord.Message) bool { return m.ID <= last })
	slices.Reverse(messages)
	return messages, nil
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
