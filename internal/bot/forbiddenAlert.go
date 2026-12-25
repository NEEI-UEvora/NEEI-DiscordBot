package bot

import (
	"NEEI-DiscordBot/internal/commands"
	"NEEI-DiscordBot/internal/config"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/omit"
	"github.com/disgoorg/snowflake/v2"
	"github.com/rs/zerolog/log"
)

// maxAlertText é o máximo de letras da mensagem no alerta. Um emoji pode contar por duas no limite de 1024 do Discord.
const maxAlertText = 500

// banConfirmWindow é o tempo que o botão Banir espera por confirmação
const banConfirmWindow = 5 * time.Minute

// muteMargin é a diferença aceite entre o silêncio do alerta e o do membro
const muteMargin = 5 * time.Second

// CustomIDs dos botões que confirmam o ban, seguidos de ":" e do ID do clique em Banir
const (
	banConfirmID = "forbiddenBanConfirm"
	banCancelID  = "forbiddenBanCancel"
)

const (
	msgAlertTaken   = "Outro moderador já tratou ou está a tratar deste alerta."
	msgNotAllowed   = "Acesso restrito aos cargos autorizados."
	msgBanDismissed = "Este pedido expirou ou já foi respondido. Se o alerta ainda tiver botões, carrega outra vez em Banir."
)

// alertAction é o que um botão do alerta faz
type alertAction struct {
	id      string
	label   string
	style   discord.ButtonStyle
	command string // Comando que faz o mesmo e que diz quem pode carregar no botão
	done    string // Resultado mostrado no alerta
	run     func(commands.Case, *bot.Client, *config.Config) error
}

var (
	banAction     = alertAction{"forbiddenBan", "Banir", discord.ButtonStyleDanger, "ban", "🔨 Banido", commands.Case.Ban}
	kickAction    = alertAction{"forbiddenKick", "Expulsar", discord.ButtonStyleSecondary, "kick", "👢 Expulso", commands.Case.Kick}
	releaseAction = alertAction{"forbiddenRelease", "Retirar silêncio", discord.ButtonStyleSuccess, "timeout", "🔊 Silêncio retirado", commands.Case.RemoveTimeout}
)

// alert é um alerta publicado, com o que é preciso para agir e para o atualizar
type alert struct {
	channelID, messageID snowflake.ID
	targetID             snowflake.ID
	muteEnd              int64 // Só no botão de retirar o silêncio
	embeds               []discord.Embed
}

// registerButtons liga os botões dos alertas a este canal
func (f *forbiddenChannel) registerButtons() {
	commands.AddComponent(banAction.id, f.askBan)
	commands.AddComponent(banConfirmID, f.confirmBan)
	commands.AddComponent(banCancelID, f.cancelBan)
	for _, action := range []alertAction{kickAction, releaseAction} {
		commands.AddComponent(action.id, func(e *events.ComponentInteractionCreate, _ *config.Config, arg string) {
			f.onButton(e, action, arg)
		})
	}
}

// buildAlert constrói o alerta para a equipa
func buildAlert(author discord.User, mute muteResult, deleted sweepResult, evidence discord.Message) discord.MessageCreate {
	title, color := "🔇 Silenciado no canal proibido", commands.ColorWarning
	muteField := discord.EmbedField{Name: "Silenciado até", Value: fmt.Sprintf("<t:%d:f>", mute.until.Unix())}
	switch {
	case mute.err != nil:
		title, color = "⚠️ Falha ao silenciar no canal proibido", commands.ColorError
		muteField.Value = "**Não foi silenciado e pode continuar a escrever.** " + commands.ModerationError(mute.err, "O Discord recusou ou não respondeu.")
	case mute.already:
		muteField.Value += "\nJá tinha este silêncio, mais longo do que o do canal proibido."
	}

	summary := fmt.Sprintf("%d em %d canais", deleted.messages, deleted.channels)
	if deleted.channels == 1 {
		summary = fmt.Sprintf("%d em 1 canal", deleted.messages)
	}
	if deleted.failedChannels > 0 {
		summary += fmt.Sprintf("\n⚠️ Falhou noutros canais (%d). Apaga-as à mão.", deleted.failedChannels)
	}

	fields := []discord.EmbedField{
		{Name: "Membro", Value: fmt.Sprintf("%s (`%s`)", author.Mention(), author.Username), Inline: omit.Ptr(true)},
		{Name: "Conta criada", Value: fmt.Sprintf("<t:%d:R>", author.ID.Time().Unix()), Inline: omit.Ptr(true)},
		muteField,
		{Name: "Mensagens apagadas", Value: summary},
	}
	fields = append(fields, evidenceFields(evidence)...)

	id := author.ID.String()
	buttons := []discord.ActionRowSubComponent{
		discord.ButtonComponent{Label: banAction.label, Style: banAction.style, CustomID: banAction.id + ":" + id},
		discord.ButtonComponent{Label: kickAction.label, Style: kickAction.style, CustomID: kickAction.id + ":" + id},
	}
	// Só há silêncio para retirar se tiver sido este alerta a aplicá-lo
	if mute.err == nil && !mute.already {
		buttons = append(buttons, discord.ButtonComponent{
			Label: releaseAction.label, Style: releaseAction.style,
			CustomID: fmt.Sprintf("%s:%s:%d", releaseAction.id, id, mute.until.Unix()),
		})
	}

	now := time.Now()
	return discord.MessageCreate{
		Embeds:     []discord.Embed{{Title: title, Color: color, Fields: fields, Timestamp: &now}},
		Components: []discord.LayoutComponent{discord.NewActionRow(buttons...)},
	}
}

// evidenceFields mostra o que a mensagem apagada tinha. Um campo vazio não aparece.
func evidenceFields(message discord.Message) []discord.EmbedField {
	texts := []string{message.Content}
	attachments, stickers := message.Attachments, message.StickerItems
	// O conteúdo de uma mensagem reencaminhada vem à parte
	for _, snapshot := range message.MessageSnapshots {
		texts = append(texts, snapshot.Message.Content)
		attachments = slices.Concat(attachments, snapshot.Message.Attachments)
		stickers = slices.Concat(stickers, snapshot.Message.StickerItems)
	}

	var fields []discord.EmbedField
	forwarded := len(message.MessageSnapshots) > 0 ||
		message.MessageReference != nil && message.MessageReference.Type == discord.MessageReferenceTypeForward
	if forwarded {
		fields = append(fields, discord.EmbedField{Name: "Tipo", Value: "Mensagem reencaminhada"})
	}
	if text := strings.TrimSpace(strings.Join(texts, "\n")); text != "" {
		fields = append(fields, discord.EmbedField{Name: "Mensagem", Value: codeBlock(text)})
	}
	if len(attachments) > 0 {
		var names []string
		for _, attachment := range attachments {
			names = append(names, attachment.Filename)
		}
		fields = append(fields, discord.EmbedField{Name: fmt.Sprintf("Anexos (%d)", len(attachments)), Value: codeBlock(strings.Join(names, "\n"))})
	}
	if len(stickers) > 0 {
		var names []string
		for _, sticker := range stickers {
			names = append(names, sticker.Name)
		}
		fields = append(fields, discord.EmbedField{Name: "Autocolante", Value: codeBlock(strings.Join(names, "\n"))})
	}
	return fields
}

// codeBlock mostra o texto sem formatação nem links clicáveis
func codeBlock(text string) string {
	// Um espaço invisível depois de cada acento impede o texto de fechar o bloco
	runes := []rune(strings.ReplaceAll(text, "`", "`\u200b"))
	if len(runes) > maxAlertText {
		runes = append(runes[:maxAlertText-1:maxAlertText-1], '…')
	}
	return "```\n" + string(runes) + "\n```"
}

// claim reserva o alerta para um moderador. Devolve false se outro já o está a tratar ou tratou.
func (f *forbiddenChannel) claim(messageID snowflake.ID) bool {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	if _, taken := f.claims[messageID]; taken {
		return false
	}
	f.claims[messageID] = time.Now()
	return true
}

func (f *forbiddenChannel) unclaim(messageID snowflake.ID) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	delete(f.claims, messageID)
}

func (f *forbiddenChannel) claimed(messageID snowflake.ID) bool {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	_, taken := f.claims[messageID]
	return taken
}

// openAlert lê o alerta de onde veio o clique, se quem clicou puder fazer a ação. Senão, explica porquê.
func openAlert(e *events.ComponentInteractionCreate, action alertAction, arg string) (alert, bool) {
	if !canAct(e, action) {
		commands.SendEphemeral(e, msgNotAllowed)
		return alert{}, false
	}

	a := alert{channelID: e.Message.ChannelID, messageID: e.Message.ID, embeds: e.Message.Embeds}
	id, muteEnd, _ := strings.Cut(arg, ":")
	var err error
	a.targetID, err = snowflake.Parse(id)
	if err == nil && action.id == releaseAction.id {
		a.muteEnd, err = strconv.ParseInt(muteEnd, 10, 64)
	}
	if err != nil {
		log.Warn().Str("custom_id", e.Data.CustomID()).Msg("Botão de alerta com CustomID inválido.")
		commands.SendEphemeral(e, "Erro interno do bot.")
		return alert{}, false
	}
	return a, true
}

// canAct indica se quem clicou pode usar o comando que faz o mesmo que o botão
func canAct(e *events.ComponentInteractionCreate, action alertAction) bool {
	return commands.HasRole(e.Member(), commands.CommandMap[action.command].RequiredRoles)
}

// onButton trata os botões do alerta que agem logo
func (f *forbiddenChannel) onButton(e *events.ComponentInteractionCreate, action alertAction, arg string) {
	a, ok := openAlert(e, action, arg)
	if !ok {
		return
	}
	if !f.claim(a.messageID) {
		commands.SendEphemeral(e, msgAlertTaken)
		return
	}
	if err := e.DeferUpdateMessage(); err != nil {
		log.Error().Err(err).Msg("Erro ao confirmar o botão do alerta.")
		f.unclaim(a.messageID)
		return
	}

	if msg, _ := f.resolve(e, action, a); msg != "" {
		followUpEphemeral(e, msg)
	}
}

// askBan pede a confirmação do ban. O alerta só fica reservado quando alguém confirmar.
func (f *forbiddenChannel) askBan(e *events.ComponentInteractionCreate, _ *config.Config, arg string) {
	a, ok := openAlert(e, banAction, arg)
	if !ok {
		return
	}
	if f.claimed(a.messageID) {
		commands.SendEphemeral(e, msgAlertTaken)
		return
	}

	// Guardamos o pedido antes de mostrar os botões, para já existir quando alguém clicar
	f.bans.Add(e.ID(), a)
	id := e.ID().String()
	err := e.CreateMessage(discord.MessageCreate{
		Embeds: []discord.Embed{{
			Title: "Confirmar ban",
			Description: fmt.Sprintf("Queres banir %s? Este pedido expira <t:%d:R>.",
				discord.UserMention(a.targetID), time.Now().Add(banConfirmWindow).Unix()),
			Color: commands.ColorWarning,
		}},
		Components: []discord.LayoutComponent{discord.NewActionRow(
			discord.NewDangerButton("Confirmar", banConfirmID+":"+id),
			discord.NewSecondaryButton("Cancelar", banCancelID+":"+id),
		)},
		Flags: discord.MessageFlagEphemeral,
	})
	if err != nil {
		f.bans.Take(e.ID())
		log.Error().Err(err).Msg("Erro ao pedir a confirmação do ban.")
	}
}

// takeBan gasta o pedido de confirmação. Num duplo clique, só um dos cliques o recebe.
func (f *forbiddenChannel) takeBan(e *events.ComponentInteractionCreate, arg string) (alert, bool) {
	// Um ID inválido fica a zero, que nunca existe
	id, _ := snowflake.Parse(arg)
	a, ok := f.bans.Take(id)
	if !ok {
		commands.SendEphemeral(e, msgBanDismissed)
	}
	return a, ok
}

func (f *forbiddenChannel) cancelBan(e *events.ComponentInteractionCreate, _ *config.Config, arg string) {
	if _, ok := f.takeBan(e, arg); ok {
		closeConfirmation(e, "Ban cancelado. O alerta continua disponível.")
	}
}

// confirmBan bane o membro. Os cargos podem ter mudado desde o primeiro clique, por isso são verificados outra vez.
func (f *forbiddenChannel) confirmBan(e *events.ComponentInteractionCreate, _ *config.Config, arg string) {
	if !canAct(e, banAction) {
		commands.SendEphemeral(e, msgNotAllowed)
		return
	}
	a, ok := f.takeBan(e, arg)
	if !ok {
		return
	}
	if !f.claim(a.messageID) {
		closeConfirmation(e, msgAlertTaken)
		return
	}
	if err := e.DeferUpdateMessage(); err != nil {
		log.Error().Err(err).Msg("Erro ao confirmar o ban do alerta.")
		f.unclaim(a.messageID)
		commands.ReplyError(e, "O membro não foi banido. Carrega outra vez em Banir no alerta.")
		return
	}

	msg, done := f.resolve(e, banAction, a)
	switch {
	case !done:
		commands.ReplyError(e, msg)
	case msg != "":
		commands.ReplyWarning(e, msg)
	default:
		commands.ReplySuccess(e, discord.UserMention(a.targetID)+" foi banido com sucesso.")
	}
}

// closeConfirmation troca o pedido de confirmação por uma mensagem
func closeConfirmation(e *events.ComponentInteractionCreate, msg string) {
	err := e.UpdateMessage(discord.MessageUpdate{
		Embeds:     &[]discord.Embed{{Description: msg, Color: commands.ColorWarning}},
		Components: &[]discord.LayoutComponent{},
	})
	if err != nil {
		log.Error().Err(err).Msg("Erro ao responder à confirmação do ban.")
	}
}

// resolve faz a ação e atualiza o alerta, que já tem de estar reservado. Se a ação não for feita, liberta-o.
// Devolve o que correu mal, se houver algo, e se a ação foi feita.
func (f *forbiddenChannel) resolve(e *events.ComponentInteractionCreate, action alertAction, a alert) (msg string, done bool) {
	if msg := f.act(e, action, a); msg != "" {
		f.unclaim(a.messageID)
		return msg, false
	}
	log.Info().Str("action", action.command).Str("id", a.targetID.String()).Str("moderator", e.User().Username).Msg("Alerta do canal proibido tratado.")

	// Daqui em diante o alerta fica reservado, porque a ação já foi feita.
	// Se a pessoa voltar a escrever no canal, há um alerta novo.
	f.forget(a.targetID)
	if err := closeAlert(e, a, action.done); err != nil {
		log.Error().Err(err).Msg("Erro ao atualizar o alerta do canal proibido.")
		return action.done + ", mas não foi possível atualizar o alerta.", true
	}
	return "", true
}

// act castiga ou liberta o membro. Devolve a razão se não o fizer.
func (f *forbiddenChannel) act(e *events.ComponentInteractionCreate, action alertAction, a alert) string {
	client := e.Client()
	var target discord.User

	member, err := client.Rest.GetMember(*e.GuildID(), a.targetID)
	switch {
	case err == nil:
		if msg := commands.CheckRank(e, *member); msg != "" {
			return msg
		}
		if action.id == releaseAction.id {
			if msg := checkMute(member.CommunicationDisabledUntil, a.muteEnd); msg != "" {
				return msg
			}
		}
		target = member.User
	case action.command == "ban" && rest.IsJSONErrorCode(err, rest.JSONErrorCodeUnknownMember):
		// Quem já saiu do servidor não tem cargos e também pode ser banido. O nome só serve para o registo.
		target.ID = a.targetID
		if user, err := client.Rest.GetUser(a.targetID); err == nil {
			target = *user
		}
	default:
		log.Error().Err(err).Str("id", a.targetID.String()).Msg("Erro ao ler o membro do alerta.")
		return commands.ModerationError(err, "ERRO: Não foi possível ler o membro. Tenta novamente.")
	}

	err = action.run(commands.Case{
		GuildID: *e.GuildID(), Target: target, Moderator: e.User(), Reason: forbiddenReason,
	}, client, f.cfg)
	if err != nil {
		log.Error().Err(err).Str("action", action.command).Str("id", a.targetID.String()).Msg("Erro ao executar o botão do alerta.")
		return commands.ModerationError(err, "ERRO: O Discord recusou a ação. Tenta novamente.")
	}
	return ""
}

// checkMute devolve uma mensagem se o silêncio atual do membro não for o do alerta
func checkMute(current *time.Time, alertEnd int64) string {
	if current == nil || !current.After(time.Now()) {
		return "Esse membro já não está silenciado."
	}
	if current.Sub(time.Unix(alertEnd, 0)).Abs() > muteMargin {
		return fmt.Sprintf("O silêncio deste membro mudou depois deste alerta e agora acaba <t:%d:f>. "+
			"Se o queres mesmo retirar, usa /retirar-timeout.", current.Unix())
	}
	return ""
}

// closeAlert mostra no alerta quem fez o quê e tira os botões
func closeAlert(e *events.ComponentInteractionCreate, a alert, done string) error {
	embeds := slices.Clone(a.embeds)
	if len(embeds) == 0 {
		// Um moderador pode ter escondido o embed
		embeds = []discord.Embed{{Title: "🔇 Silenciado no canal proibido", Color: commands.ColorWarning}}
	}
	embeds[0].Fields = append(slices.Clone(embeds[0].Fields), discord.EmbedField{
		Name: "Resultado", Value: fmt.Sprintf("%s por %s <t:%d:R>", done, e.User().Mention(), time.Now().Unix()),
	})
	_, err := e.Client().Rest.UpdateMessage(a.channelID, a.messageID, discord.MessageUpdate{
		Embeds:     &embeds,
		Components: &[]discord.LayoutComponent{},
	})
	return err
}

// followUpEphemeral responde só a quem carregou no botão, sem mexer no alerta
func followUpEphemeral(e *events.ComponentInteractionCreate, msg string) {
	_, err := e.Client().Rest.CreateFollowupMessage(e.ApplicationID(), e.Token(), discord.MessageCreate{
		Content: msg, Flags: discord.MessageFlagEphemeral,
	})
	if err != nil {
		log.Error().Err(err).Msg("Erro ao responder ao botão do alerta.")
	}
}

// ensureWarning publica o aviso no canal proibido, se ainda não estiver entre as últimas mensagens
func (f *forbiddenChannel) ensureWarning(client *bot.Client) {
	if f.cfg.MuteChannelID == "" {
		return
	}
	logger := log.With().Str("component", "forbiddenChannel").Str("channel", f.cfg.MuteChannelID).Logger()

	channelID, err := snowflake.Parse(f.cfg.MuteChannelID)
	if err != nil {
		logger.Warn().Err(err).Msg("FORBIDDEN_CHANNEL_ID inválido.")
		return
	}
	messages, err := client.Rest.GetMessages(channelID, 0, 0, 0, 50)
	if err != nil {
		logger.Warn().Err(err).Msg("Não foi possível ler o canal proibido.")
		return
	}
	for _, message := range messages {
		// O ApplicationID vem do token, por isso é o ID do utilizador do bot
		if message.Author.ID == client.ApplicationID {
			return
		}
	}

	_, err = client.Rest.CreateMessage(channelID, discord.MessageCreate{Embeds: []discord.Embed{{
		Title: "⛔ Não escrevas neste canal",
		Description: fmt.Sprintf("Este canal serve para apanhar contas roubadas e bots de spam. Se escreveres aqui:\n"+
			"- ficas silenciado durante %d minutos;\n"+
			"- as tuas mensagens recentes são apagadas em todos os canais;\n"+
			"- a equipa é avisada e pode expulsar-te ou banir-te.", f.cfg.AutoMuteDuration),
		Color:  commands.ColorError,
		Footer: commands.Footer(),
	}}})
	if err != nil {
		logger.Warn().Err(err).Msg("Não foi possível publicar o aviso no canal proibido.")
	}
}
