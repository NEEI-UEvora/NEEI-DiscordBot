package commands

import (
	"NEEI-DiscordBot/internal/config"
	"NEEI-DiscordBot/internal/moderation"
	"fmt"
	"time"

	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/omit"
	"github.com/disgoorg/snowflake/v2"
	"github.com/rs/zerolog/log"
)

// maxAuditReason é o limite do Discord para a razão no registo de auditoria
const maxAuditReason = 512

// Respostas dos comandos de moderação quando o membro não pode ser castigado
const (
	msgHigherRank   = "Não podes fazer isto a um membro com um cargo igual ou superior ao teu."
	msgNotInServer  = "Esse membro não está no servidor."
	msgRankFailed   = "ERRO: Não foi possível verificar os cargos. Tenta novamente."
	msgBotForbidden = "O bot não tem permissão para isto. O cargo dele tem de estar acima dos cargos do membro."
)

// CheckRank devolve uma mensagem de erro se quem usou o bot, ou o próprio bot, não estiver acima do membro.
// O Discord só compara o membro com o cargo do bot, por isso a primeira verificação é nossa. A segunda evita
// avisar o membro de um castigo que o Discord ia recusar.
func CheckRank(e Interaction, target discord.Member) string {
	guild, err := e.Client().Rest.GetGuild(*e.GuildID(), false)
	if err != nil {
		log.Error().Err(err).Str("component", "checkRank").Msg("Erro ao ler os cargos do servidor.")
		return msgRankFailed
	}

	positions := make(map[snowflake.ID]int, len(guild.Roles))
	for _, role := range guild.Roles {
		positions[role.ID] = role.Position
	}

	actorRank := moderation.NewRank(e.User().ID == guild.OwnerID, e.Member().RoleIDs, positions)
	targetRank := moderation.NewRank(target.User.ID == guild.OwnerID, target.RoleIDs, positions)
	if !actorRank.Above(targetRank) {
		return msgHigherRank
	}

	self, err := e.Client().Rest.GetMember(*e.GuildID(), e.Client().ApplicationID)
	if err != nil {
		// Sem saber os cargos do bot, deixamos o Discord decidir
		log.Warn().Err(err).Str("component", "checkRank").Msg("Não foi possível ler os cargos do bot.")
		return ""
	}
	if !moderation.NewRank(false, self.RoleIDs, positions).Above(targetRank) {
		return msgBotForbidden
	}
	return ""
}

// ModerationError explica a recusa do Discord, ou devolve a mensagem dada se a causa não for conhecida
func ModerationError(err error, fallback string) string {
	switch {
	case rest.IsJSONErrorCode(err, rest.JSONErrorCodeLackPermissionsToPerformAction, rest.JSONErrorCodeMissingAccess):
		return msgBotForbidden
	case rest.IsJSONErrorCode(err, rest.JSONErrorCodeUnknownMember):
		return msgNotInServer
	default:
		return fallback
	}
}

// Case descreve um castigo: quem o aplica, a quem e porquê
type Case struct {
	GuildID   snowflake.ID
	Target    discord.User
	Moderator discord.User
	Reason    string

	Duration   time.Duration // só no Timeout
	DeleteTime time.Duration // só no Ban, tempo de mensagens a apagar
}

// Timeout silencia o membro, avisa-o por mensagem privada e regista a ação
func (c Case) Timeout(client *bot.Client, cfg *config.Config) error {
	until, err := c.Mute(client)
	if err != nil {
		return err
	}

	c.NotifyTimeout(client, until, "")
	c.log(client, cfg, "🔇 Membro silenciado", ColorWarning, discord.EmbedField{Name: "Até", Value: fmt.Sprintf("<t:%d:f>", until.Unix())})
	return nil
}

// Mute só silencia o membro, para quem trata do aviso e do registo de outra forma. Devolve o fim do silêncio.
func (c Case) Mute(client *bot.Client) (time.Time, error) {
	until := time.Now().Add(c.Duration)
	_, err := client.Rest.UpdateMember(c.GuildID, c.Target.ID, discord.MemberUpdate{
		CommunicationDisabledUntil: omit.NewPtr(until),
	}, c.auditReason())
	return until, err
}

// NotifyTimeout avisa o membro silenciado por mensagem privada. A explicação é opcional.
func (c Case) NotifyTimeout(client *bot.Client, until time.Time, explanation string) {
	msg := fmt.Sprintf("Foste silenciado no servidor do NEEI até <t:%d:f>.", until.Unix())
	if explanation != "" {
		msg += "\n" + explanation
	}
	c.notify(client, msg)
}

// RemoveTimeout retira o silêncio do membro e regista a ação
func (c Case) RemoveTimeout(client *bot.Client, cfg *config.Config) error {
	_, err := client.Rest.UpdateMember(c.GuildID, c.Target.ID, discord.MemberUpdate{
		CommunicationDisabledUntil: omit.New[*time.Time](nil),
	}, c.auditReason())
	if err != nil {
		return err
	}

	c.log(client, cfg, "🔊 Silêncio retirado", ColorSuccess)
	return nil
}

// Kick expulsa o membro, avisa-o por mensagem privada e regista a ação
func (c Case) Kick(client *bot.Client, cfg *config.Config) error {
	// Depois de sair do servidor, o bot pode já não conseguir falar com a pessoa
	undo := c.notify(client, "Foste expulso do servidor do NEEI. Podes voltar com um novo convite.")
	if err := client.Rest.RemoveMember(c.GuildID, c.Target.ID, c.auditReason()); err != nil {
		undo()
		return err
	}

	c.log(client, cfg, "👢 Membro expulso", ColorError)
	return nil
}

// Ban bane o membro, avisa-o por mensagem privada e regista a ação
func (c Case) Ban(client *bot.Client, cfg *config.Config) error {
	undo := c.notify(client, "Foste banido do servidor do NEEI.")
	if err := client.Rest.AddBan(c.GuildID, c.Target.ID, c.DeleteTime, c.auditReason()); err != nil {
		undo()
		return err
	}

	var fields []discord.EmbedField
	if c.DeleteTime > 0 {
		since := time.Now().Add(-c.DeleteTime).Unix()
		fields = append(fields, discord.EmbedField{Name: "Mensagens apagadas desde", Value: fmt.Sprintf("<t:%d:f>", since)})
	}
	c.log(client, cfg, "🔨 Membro banido", ColorError, fields...)
	return nil
}

// auditReason junta o moderador à razão, porque o registo do Discord só mostra o bot
func (c Case) auditReason() rest.RequestOpt {
	reason := []rune("@" + c.Moderator.Username + ": " + c.Reason)
	return rest.WithReason(string(reason[:min(len(reason), maxAuditReason)]))
}

// notify avisa a pessoa por mensagem privada. Falhar é normal, porque há quem as bloqueie.
// A função devolvida apaga o aviso, para o caso de o castigo falhar.
func (c Case) notify(client *bot.Client, msg string) (undo func()) {
	undo = func() {}
	if c.Target.Bot {
		return undo
	}
	if c.Reason != "" {
		msg += "\n**Razão:** " + c.Reason
	}

	channel, err := client.Rest.CreateDMChannel(c.Target.ID)
	if err != nil {
		log.Info().Err(err).Str("id", c.Target.ID.String()).Msg("Não foi possível avisar o membro por mensagem privada.")
		return undo
	}
	sent, err := client.Rest.CreateMessage(channel.ID(), discord.MessageCreate{
		Embeds: []discord.Embed{{Description: msg, Color: ColorWarning, Footer: Footer()}},
	})
	if err != nil {
		log.Info().Err(err).Str("id", c.Target.ID.String()).Msg("Não foi possível avisar o membro por mensagem privada.")
		return undo
	}
	return func() {
		if err := client.Rest.DeleteMessage(channel.ID(), sent.ID); err != nil {
			log.Error().Err(err).Str("id", c.Target.ID.String()).Msg("Erro ao apagar o aviso de um castigo que falhou.")
		}
	}
}

// log publica o castigo no canal de registo
func (c Case) log(client *bot.Client, cfg *config.Config, title string, color int, extra ...discord.EmbedField) {
	fields := []discord.EmbedField{
		{Name: "Membro", Value: fmt.Sprintf("%s (%s)", c.Target.Mention(), c.Target.Username), Inline: omit.Ptr(true)},
		{Name: "Moderador", Value: c.Moderator.Mention(), Inline: omit.Ptr(true)},
	}
	fields = append(fields, extra...)
	if c.Reason != "" {
		fields = append(fields, discord.EmbedField{Name: "Razão", Value: c.Reason})
	}
	now := time.Now()
	_, _ = SendLog(client, cfg.LogChannelID, discord.MessageCreate{
		Embeds: []discord.Embed{{Title: title, Color: color, Fields: fields, Timestamp: &now}},
	})
}

// SendLog publica uma mensagem num canal da equipa, sem mencionar ninguém. Sem canal configurado, não faz nada
// e devolve nil.
func SendLog(client *bot.Client, channel string, message discord.MessageCreate) (sent *discord.Message, err error) {
	if channel == "" {
		return nil, nil
	}
	channelID, err := snowflake.Parse(channel)
	if err == nil {
		message.AllowedMentions = &discord.AllowedMentions{
			Parse: []discord.AllowedMentionType{}, Roles: []snowflake.ID{}, Users: []snowflake.ID{},
		}
		sent, err = client.Rest.CreateMessage(channelID, message)
	}
	if err != nil {
		log.Error().Err(err).Str("channel", channel).Msg("Erro ao publicar no canal de registo.")
	}
	return sent, err
}
