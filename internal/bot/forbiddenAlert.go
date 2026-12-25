package bot

import (
	"NEEI-DiscordBot/internal/commands"
	"NEEI-DiscordBot/internal/config"
	"fmt"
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

// alertAction é o que um botão do alerta faz
type alertAction struct {
	id      string
	label   string
	style   discord.ButtonStyle
	command string // Comando que faz o mesmo e que diz quem pode carregar no botão
	done    string // Resultado mostrado no alerta
	run     func(commands.Case, *bot.Client, *config.Config) error
}

// alertActions são os botões do alerta, por ordem
var alertActions = []alertAction{
	{"forbiddenBan", "Banir", discord.ButtonStyleDanger, "ban", "🔨 Banido", commands.Case.Ban},
	{"forbiddenKick", "Expulsar", discord.ButtonStyleSecondary, "kick", "👢 Expulso", commands.Case.Kick},
	{"forbiddenRelease", "Retirar silêncio", discord.ButtonStyleSuccess, "timeout", "🔊 Silêncio retirado", commands.Case.RemoveTimeout},
}

// registerButtons liga os botões dos alertas a este canal
func (f *forbiddenChannel) registerButtons() {
	for _, action := range alertActions {
		commands.AddComponent(action.id, func(e *events.ComponentInteractionCreate, _ *config.Config, arg string) {
			f.onButton(e, action, arg)
		})
	}
}

// buildAlert constrói o alerta para a equipa
func buildAlert(author discord.User, until time.Time, muteErr error, deleted sweepResult, text string) discord.MessageCreate {
	mute := fmt.Sprintf("<t:%d:f>", until.Unix())
	title, color := "🔇 Silenciado no canal proibido", commands.ColorWarning
	if muteErr != nil {
		title, color = "⚠️ Falha ao silenciar no canal proibido", commands.ColorError
		mute = "**Não foi silenciado e pode continuar a escrever.** " + commands.ModerationError(muteErr, "O Discord recusou ou não respondeu.")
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
		{Name: "Silenciado até", Value: mute},
		{Name: "Mensagens apagadas", Value: summary},
	}
	if strings.TrimSpace(text) != "" {
		fields = append(fields, discord.EmbedField{Name: "Mensagem", Value: codeBlock(text)})
	}

	var buttons []discord.ActionRowSubComponent
	for _, action := range alertActions {
		buttons = append(buttons, discord.ButtonComponent{
			Label: action.label, Style: action.style, CustomID: action.id + ":" + author.ID.String(),
		})
	}

	now := time.Now()
	return discord.MessageCreate{
		Embeds:     []discord.Embed{{Title: title, Color: color, Fields: fields, Timestamp: &now}},
		Components: []discord.LayoutComponent{discord.NewActionRow(buttons...)},
	}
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

// onButton trata os botões do alerta
func (f *forbiddenChannel) onButton(e *events.ComponentInteractionCreate, action alertAction, arg string) {
	if !commands.HasRole(e.Member(), commands.CommandMap[action.command].RequiredRoles) {
		commands.SendEphemeral(e, "Acesso restrito aos cargos autorizados.")
		return
	}
	targetID, err := snowflake.Parse(arg)
	if err != nil {
		log.Warn().Str("custom_id", e.Data.CustomID()).Msg("Botão de alerta com ID de membro inválido.")
		commands.SendEphemeral(e, "Erro interno do bot.")
		return
	}
	if !f.claim(e.Message.ID) {
		commands.SendEphemeral(e, "Outro moderador já tratou ou está a tratar deste alerta.")
		return
	}

	if err := e.DeferUpdateMessage(); err != nil {
		log.Error().Err(err).Msg("Erro ao confirmar o botão do alerta.")
		f.unclaim(e.Message.ID)
		return
	}

	if msg := f.act(e, action, targetID); msg != "" {
		f.unclaim(e.Message.ID)
		followUpEphemeral(e, msg)
		return
	}
	log.Info().Str("action", action.command).Str("id", targetID.String()).Str("moderator", e.User().Username).Msg("Alerta do canal proibido tratado.")

	// Daqui em diante o alerta fica reservado, porque a ação já foi feita
	if action.command == "timeout" {
		f.forget(targetID)
	}
	if err := closeAlert(e, action.done); err != nil {
		log.Error().Err(err).Msg("Erro ao atualizar o alerta do canal proibido.")
		followUpEphemeral(e, action.done+", mas não foi possível atualizar o alerta.")
	}
}

// act castiga ou liberta o membro. Devolve a razão se não o fizer.
func (f *forbiddenChannel) act(e *events.ComponentInteractionCreate, action alertAction, targetID snowflake.ID) string {
	client := e.Client()
	var target discord.User

	member, err := client.Rest.GetMember(*e.GuildID(), targetID)
	switch {
	case err == nil:
		if msg := commands.CheckRank(e, *member); msg != "" {
			return msg
		}
		target = member.User
	case action.command == "ban" && rest.IsJSONErrorCode(err, rest.JSONErrorCodeUnknownMember):
		// Quem já saiu do servidor não tem cargos e também pode ser banido. O nome só serve para o registo.
		target.ID = targetID
		if user, err := client.Rest.GetUser(targetID); err == nil {
			target = *user
		}
	default:
		log.Error().Err(err).Str("id", targetID.String()).Msg("Erro ao ler o membro do alerta.")
		return commands.ModerationError(err, "ERRO: Não foi possível ler o membro. Tenta novamente.")
	}

	err = action.run(commands.Case{
		GuildID: *e.GuildID(), Target: target, Moderator: e.User(), Reason: forbiddenReason,
	}, client, f.cfg)
	if err != nil {
		log.Error().Err(err).Str("action", action.command).Str("id", targetID.String()).Msg("Erro ao executar o botão do alerta.")
		return commands.ModerationError(err, "ERRO: O Discord recusou a ação. Tenta novamente.")
	}
	return ""
}

// closeAlert mostra no alerta quem fez o quê e tira os botões
func closeAlert(e *events.ComponentInteractionCreate, done string) error {
	embeds := e.Message.Embeds
	if len(embeds) == 0 {
		// Um moderador pode ter escondido o embed
		embeds = []discord.Embed{{Title: "🔇 Silenciado no canal proibido", Color: commands.ColorWarning}}
	}
	embeds[0].Fields = append(embeds[0].Fields, discord.EmbedField{
		Name: "Resultado", Value: fmt.Sprintf("%s por %s <t:%d:R>", done, e.User().Mention(), time.Now().Unix()),
	})
	_, err := e.Client().Rest.UpdateInteractionResponse(e.ApplicationID(), e.Token(), discord.MessageUpdate{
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
