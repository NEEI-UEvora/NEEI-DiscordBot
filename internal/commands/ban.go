package commands

import (
	"NEEI-DiscordBot/internal/config"
	"NEEI-DiscordBot/internal/moderation"
	"NEEI-DiscordBot/internal/pending"
	"fmt"
	"strings"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/omit"
	"github.com/disgoorg/snowflake/v2"
	"github.com/rs/zerolog/log"
)

// maxBanDelete é o máximo de tempo que o Discord aceita para apagar mensagens ao banir
const maxBanDelete = 7 * 24 * time.Hour

// banConfirmWindow é o tempo que um pedido de ban espera por confirmação
const banConfirmWindow = 5 * time.Minute

// CustomIDs dos botões, seguidos de ":" e do ID do pedido
const (
	banConfirmID = "ban_confirmar"
	banCancelID  = "ban_cancelar"
)

// msgBanExpired também aparece num duplo clique, em que o primeiro pode ter banido o membro
const msgBanExpired = "Este pedido expirou ou já foi respondido. Se o membro não foi banido, usa /ban novamente."

// pendingBans guarda os bans por confirmar, pelo ID da interação do comando
var pendingBans = pending.New[snowflake.ID, Case](banConfirmWindow)

func init() {
	AddComponent(banConfirmID, confirmBan)
	AddComponent(banCancelID, cancelBan)
	AddCommand(func(cfg *config.Config) BotCommand {
		return BotCommand{

			Definition: discord.SlashCommandCreate{
				Name:        "ban",
				Description: "Bane um membro",
				Options: []discord.ApplicationCommandOption{
					discord.ApplicationCommandOptionUser{
						Name: "membro", Description: "Membro a ser banido",
						Required: true,
					},
					discord.ApplicationCommandOptionString{
						Name: "razao", Description: "Razão pela qual o membro é banido, enviada também ao membro",
						Required:  true,
						MaxLength: omit.Ptr(maxAuditReason),
					},
					discord.ApplicationCommandOptionString{
						Name: "apagar", Description: "Apaga as mensagens enviadas neste tempo (e.g 30m, 24h, 7d), até 7 dias",
						Required: false,
					},
				},
			},

			Handler:       banHandler,
			RequiredRoles: banRoles(cfg),
			Cooldown:      5 * time.Second,
			Ephemeral:     true,
		}
	})
}

// banRoles são os cargos que podem banir
func banRoles(cfg *config.Config) []string {
	return []string{cfg.RoleDev, cfg.RoleDirecao, cfg.RolePresiApe, cfg.RolePresiDeptec}
}

// banHandler valida o pedido e mostra quem vai ser banido. O ban só acontece no botão de confirmar.
func banHandler(e *events.ApplicationCommandInteractionCreate) {

	// Detetamos o user a ser banido, a razão e o tempo de mensagens a apagar nas options
	data := e.SlashCommandInteractionData()
	user := data.User("membro")
	reason := strings.TrimSpace(data.String("razao"))

	// Verifica se o ID de user a ser banido é o mesmo do User que invocou a interação
	if user.ID == e.User().ID {
		ReplyWarning(e, "Não te podes banir a ti próprio.")
		return
	}
	if reason == "" {
		ReplyWarning(e, "Não podes banir um membro sem razão.")
		return
	}

	// Sem o argumento não apagamos mensagens
	var deleteTime time.Duration
	if value, ok := data.OptString("apagar"); ok {
		var err error
		deleteTime, err = moderation.ParseDuration(value, time.Second, maxBanDelete)
		if err != nil {
			ReplyWarning(e, "O membro não foi banido. O tempo de mensagens a apagar tem de estar entre 1s e 7d (e.g 30m, 24h, 7d).")
			return
		}
	}

	// Quem já saiu do servidor não tem cargos e também pode ser banido
	var member *discord.Member
	if target, ok := data.OptMember("membro"); ok {
		if msg := CheckRank(e, target.Member); msg != "" {
			ReplyWarning(e, msg)
			return
		}
		member = &target.Member
	}

	// Guardamos o pedido antes de mostrar os botões, para já existir quando alguém clicar
	request := Case{GuildID: *e.GuildID(), Target: user, Moderator: e.User(), Reason: reason, DeleteTime: deleteTime}
	pendingBans.Add(e.ID(), request)

	content := ""
	id := e.ID().String()
	_, err := e.Client().Rest.UpdateInteractionResponse(e.ApplicationID(), e.Token(), discord.MessageUpdate{
		Content: &content,
		Embeds:  &[]discord.Embed{banEmbed(request, member)},
		Components: &[]discord.LayoutComponent{discord.ActionRowComponent{Components: []discord.ActionRowSubComponent{
			discord.NewDangerButton("Confirmar", banConfirmID+":"+id),
			discord.NewSecondaryButton("Cancelar", banCancelID+":"+id),
		}}},
	})
	if err != nil {
		pendingBans.Take(e.ID())
		log.Error().Err(err).Str("component", "commandBan").Str("id", user.ID.String()).Msg("Erro ao pedir a confirmação do ban.")
		ReplyError(e, "ERRO: Falha ao pedir a confirmação. O membro não foi banido.")
	}
}

// banEmbed mostra quem vai ser banido. O member é nil se a pessoa já não estiver no servidor.
func banEmbed(request Case, member *discord.Member) discord.Embed {
	inline := omit.Ptr(true)
	user := request.Target
	fields := []discord.EmbedField{
		{Name: "Membro", Value: fmt.Sprintf("%s (`%s`)", user.Mention(), user.Username)},
		{Name: "Conta criada", Value: fmt.Sprintf("<t:%d:D> (<t:%[1]d:R>)", user.CreatedAt().Unix()), Inline: inline},
	}

	if member == nil {
		fields = append(fields, discord.EmbedField{Name: "Entrou no servidor", Value: "Já não está no servidor", Inline: inline})
	} else {
		if member.JoinedAt != nil {
			fields = append(fields, discord.EmbedField{Name: "Entrou no servidor", Value: fmt.Sprintf("<t:%d:D> (<t:%[1]d:R>)", member.JoinedAt.Unix()), Inline: inline})
		}
		fields = append(fields, discord.EmbedField{Name: "Cargos", Value: roleList(member.RoleIDs)})
	}

	deleted := "Nenhuma"
	if request.DeleteTime > 0 {
		deleted = "Todas as enviadas no período de " + moderation.FormatDuration(request.DeleteTime) + " antes do ban"
	}
	fields = append(fields,
		discord.EmbedField{Name: "Razão", Value: request.Reason},
		discord.EmbedField{Name: "Mensagens a apagar", Value: deleted},
	)

	return discord.Embed{
		Title:       "Confirmar ban",
		Description: fmt.Sprintf("O membro só é banido se confirmares. Este pedido expira <t:%d:R>.", time.Now().Add(banConfirmWindow).Unix()),
		Color:       ColorWarning,
		Thumbnail:   &discord.EmbedResource{URL: user.EffectiveAvatarURL()},
		Fields:      fields,
	}
}

// roleList menciona os cargos, sem passar dos 1024 caracteres que cabem num campo
func roleList(roles []snowflake.ID) string {
	const maxRoles = 30
	if len(roles) == 0 {
		return "Nenhum"
	}
	var mentions []string
	for _, role := range roles[:min(len(roles), maxRoles)] {
		mentions = append(mentions, discord.RoleMention(role))
	}
	list := strings.Join(mentions, " ")
	if extra := len(roles) - maxRoles; extra > 0 {
		list += fmt.Sprintf(" e mais %d", extra)
	}
	return list
}

// findPendingBan devolve o pedido de um botão, sem o gastar, se quem clicou for quem o fez
func findPendingBan(e *events.ComponentInteractionCreate, arg string) (snowflake.ID, bool) {
	// Um ID inválido fica a zero, que nunca existe
	id, _ := snowflake.Parse(arg)
	request, ok := pendingBans.Get(id)
	if !ok {
		SendEphemeral(e, msgBanExpired)
		return 0, false
	}
	if request.Moderator.ID != e.User().ID {
		SendEphemeral(e, "Só quem pediu este ban lhe pode responder.")
		return 0, false
	}
	return id, true
}

// takePendingBan gasta o pedido e troca os botões por uma mensagem
func takePendingBan(e *events.ComponentInteractionCreate, id snowflake.ID, msg string) (Case, bool) {
	// Num duplo clique, só um dos cliques chega a receber o pedido
	request, ok := pendingBans.Take(id)
	if !ok {
		SendEphemeral(e, msgBanExpired)
		return Case{}, false
	}
	err := e.UpdateMessage(discord.MessageUpdate{
		Embeds:     &[]discord.Embed{{Description: msg, Color: ColorWarning}},
		Components: &[]discord.LayoutComponent{},
	})
	if err != nil {
		log.Error().Err(err).Str("component", "commandBan").Msg("Erro ao responder ao botão do ban. O membro não foi banido.")
		ReplyError(e, "O membro não foi banido, usa /ban novamente.")
		return Case{}, false
	}
	return request, true
}

// cancelBan trata o botão de cancelar
func cancelBan(e *events.ComponentInteractionCreate, _ *config.Config, arg string) {
	if id, ok := findPendingBan(e, arg); ok {
		takePendingBan(e, id, "Ban cancelado. O membro não foi banido.")
	}
}

// confirmBan trata o botão de confirmar. Os cargos podem ter mudado desde o comando, por isso são verificados outra vez.
func confirmBan(e *events.ComponentInteractionCreate, cfg *config.Config, arg string) {
	id, ok := findPendingBan(e, arg)
	if !ok {
		return
	}
	if !HasRole(e.Member(), banRoles(cfg)) {
		SendEphemeral(e, "Acesso restrito aos cargos autorizados.")
		return
	}
	request, ok := takePendingBan(e, id, "A banir o membro...")
	if !ok {
		return
	}

	logger := log.With().Str("component", "commandBan").Str("id", request.Target.ID.String()).Str("moderador", e.User().Username).Logger()

	// Quem saiu entretanto também pode ser banido
	target, err := e.Client().Rest.GetMember(request.GuildID, request.Target.ID)
	switch {
	case err == nil:
		if msg := CheckRank(e, *target); msg != "" {
			ReplyWarning(e, msg)
			return
		}
	case !rest.IsJSONErrorCode(err, rest.JSONErrorCodeUnknownMember):
		logger.Error().Err(err).Msg("Erro ao ler o membro a banir.")
		ReplyError(e, "ERRO: Não foi possível verificar os cargos. O membro não foi banido, usa /ban novamente.")
		return
	}

	// Execução comando
	if err := request.Ban(e.Client(), cfg); err != nil {
		logger.Error().Err(err).Msg("Erro ao banir membro.")
		ReplyError(e, ModerationError(err, "ERRO: Falha ao banir membro."))
		return
	}

	msg := "**" + request.Target.Username + "** foi banido com sucesso."
	if request.DeleteTime > 0 {
		msg += fmt.Sprintf(" As mensagens enviadas desde <t:%d:f> foram apagadas.", time.Now().Add(-request.DeleteTime).Unix())
	}
	ReplySuccess(e, msg)
	logger.Info().Msg("Membro banido.")
}
