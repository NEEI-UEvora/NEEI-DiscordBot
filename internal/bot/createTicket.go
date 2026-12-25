package bot

import (
	"NEEI-DiscordBot/internal/commands"
	"NEEI-DiscordBot/internal/config"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/omit"
	"github.com/disgoorg/snowflake/v2"
	"github.com/rs/zerolog/log"
)

// ticketPermissions é o que pode fazer num ticket quem tem acesso a ele
const ticketPermissions = discord.PermissionViewChannel | discord.PermissionSendMessages | discord.PermissionReadMessageHistory

// ticketSubjects são os assuntos que se podem escolher no formulário
var ticketSubjects = []string{"Ajuda", "Sugestão", "Denúncia"}

func init() {
	commands.AddComponent("ticketCreateButton", openTicketModal)
	commands.AddComponent("ticketCloseButton", confirmCloseTicket)
	commands.AddComponent("ticketCloseConfirm", closeTicket)
	commands.AddModal("ticketCreationModal", submitTicket)
}

// openTicketModal mostra o formulário para descrever o problema
func openTicketModal(e *events.ComponentInteractionCreate, _ *config.Config, _ string) {
	input := discord.TextInputComponent{
		CustomID:    "ticketReason",
		Style:       discord.TextInputStyleParagraph,
		Placeholder: "Ex. Não consigo falar no canal de voz, ou tenho uma sugestão para o servidor.",
		Required:    true,
		MinLength:   omit.Ptr(10),
		MaxLength:   2000,
	}
	var subjects []discord.StringSelectMenuOption
	for _, subject := range ticketSubjects {
		subjects = append(subjects, discord.StringSelectMenuOption{Label: subject, Value: subject})
	}
	err := e.Modal(discord.ModalCreate{
		CustomID: "ticketCreationModal",
		Title:    "Criar Ticket",
		Components: []discord.LayoutComponent{
			discord.NewLabel("Assunto", discord.StringSelectMenuComponent{
				CustomID: "ticketSubject", Placeholder: "Escolhe o assunto", Required: true, Options: subjects,
			}),
			discord.NewLabel("Descreve o teu problema:", input),
		},
	})
	if err != nil {
		log.Error().Err(err).Msg("Erro ao abrir modal de criação de ticket.")
	}
}

// ticketForm é o que a pessoa preencheu no formulário
type ticketForm struct {
	subject     string
	description string
}

// failure devolve a mensagem com a descrição, para a pessoa não ter de a escrever outra vez
func (f ticketForm) failure(msg string) string { return msg + commands.SubmittedText(f.description) }

// submitTicket abre o ticket com a descrição do formulário
func submitTicket(e *events.ModalSubmitInteractionCreate, cfg *config.Config, _ string) {
	if err := commands.DeferResponse(e, true); err != nil {
		return
	}

	ticket := ticketForm{subject: "Não indicado", description: e.Data.Text("ticketReason")}
	if subject := e.Data.StringValues("ticketSubject"); len(subject) == 1 && slices.Contains(ticketSubjects, subject[0]) {
		ticket.subject = subject[0]
	}

	channel, err := e.Client().Rest.GetChannel(e.Channel().ID())
	// Num tópico, o ParentID é o canal onde ele está, e a categoria é a desse canal
	if thread, ok := channel.(discord.GuildThread); ok && err == nil {
		channel, err = e.Client().Rest.GetChannel(*thread.ParentID())
	}
	if err != nil {
		log.Error().Err(err).Msg("Erro ao obter canal para ticket.")
		commands.ReplyError(e, ticket.failure("Erro interno do bot."))
		return
	}

	// O ticket fica na categoria do canal onde está o botão
	var categoryID *snowflake.ID
	if guildChannel, ok := channel.(discord.GuildChannel); ok {
		categoryID = guildChannel.ParentID()
	}

	createTicket(e, ticket, categoryID, cfg)
}

// ticketMutex impede que dois formulários enviados ao mesmo tempo abram dois tickets
var ticketMutex sync.Mutex

func createTicket(e *events.ModalSubmitInteractionCreate, ticket ticketForm, categoryID *snowflake.ID, cfg *config.Config) {
	client := e.Client()
	guildID := *e.GuildID()
	userName := e.User().Username

	ticketMutex.Lock()
	defer ticketMutex.Unlock()

	exists, err := ticketExists(client, guildID, categoryID, e.User())
	if err != nil {
		log.Error().Err(err).Str("component", "createTicket").Msg("Erro ao verificar existência de ticket.")
		commands.ReplyError(e, ticket.failure("Erro interno do bot, tenta novamente mais tarde."))
		return
	}

	if exists {
		log.Info().Str("user", userName).Msg("Utilizador tentou criar um ticket, mas já existe um aberto.")
		commands.ReplyWarning(e, ticket.failure("Já tens um ticket aberto. Por favor fecha o ticket atual antes de abrir um novo."))
		return
	}

	access, notified, err := ticketRoles(cfg)
	if err != nil {
		log.Error().Err(err).Str("component", "createTicket").Msg("Erro ao ler os cargos dos tickets.")
		commands.ReplyError(e, ticket.failure("Ocorreu um erro ao criar o ticket. Por favor tenta novamente mais tarde."))
		return
	}

	overwrites := ticketOverwrites(guildID, client.ApplicationID, e.User().ID, access)
	newChannel := discord.GuildTextChannelCreate{
		Name:                 "ticket-" + userName,
		Topic:                ticketTopic(e.User().ID),
		PermissionOverwrites: overwrites,
	}
	if categoryID != nil {
		newChannel.ParentID = *categoryID
	}

	channel, err := client.Rest.CreateGuildChannel(guildID, newChannel)
	if rest.IsJSONErrorCode(err, rest.JSONErrorCodeLackPermissionsToPerformAction) {
		// O Discord só deixa negar permissões que o bot tem
		log.Warn().Msg("O bot não tem permissão para criar tópicos, por isso não os consegue impedir nos tickets.")
		overwrites[0] = discord.RolePermissionOverwrite{RoleID: guildID, Deny: discord.PermissionViewChannel}
		channel, err = client.Rest.CreateGuildChannel(guildID, newChannel)
	}
	if err != nil {
		log.Error().Err(err).Str("component", "createTicket").Msg("Erro ao criar canal de ticket.")
		commands.ReplyError(e, ticket.failure("Ocorreu um erro ao criar o ticket. Por favor tenta novamente mais tarde."))
		return
	}

	log.Info().Str("channel", channel.ID().String()).Msg("Canal de ticket criado com sucesso!")

	if err := initTicketMessage(client, ticket, channel.ID(), e.User().ID, notified); err != nil {
		log.Error().Err(err).Str("channel", channel.ID().String()).Msg("Erro ao enviar mensagem inicial do ticket.")
		commands.ReplyWarning(e, ticket.failure("O canal "+channel.Mention()+" foi criado, mas não consegui publicar lá o teu pedido nem avisar a equipa. Copia o teu texto para lá."))
		return
	}
	commands.ReplySuccess(e, "Ticket criado com sucesso! Dirige-te ao canal "+channel.Mention()+".")
}

// ticketRoles devolve os cargos que têm acesso aos tickets e, desses, os que são avisados de cada novo.
// Um cargo por configurar é ignorado, mas um inválido é um erro, para ninguém ficar sem acesso por engano.
func ticketRoles(cfg *config.Config) (access, notified []snowflake.ID, err error) {
	// TODO: Decidir que roles vão ter acesso a estes canais, provavelmente APE, TEC, DIR
	for _, role := range []struct {
		name, id string
		notify   bool
	}{
		{"ROLE_DEV", cfg.RoleDev, false},
		{"ROLE_DIRECAO", cfg.RoleDirecao, false},
		{"ROLE_PRESI_APE", cfg.RolePresiApe, true},
		{"ROLE_VICE_PRESI_APE", cfg.RoleVicePresiApe, true},
	} {
		if role.id == "" {
			log.Warn().Str("variavel", role.name).Msg("Cargo por configurar. O ticket é criado sem ele.")
			continue
		}
		roleID, err := snowflake.Parse(role.id)
		if err != nil {
			return nil, nil, fmt.Errorf("ID de cargo inválido em %s: %w", role.name, err)
		}
		// O Discord recusa listas com o mesmo cargo duas vezes
		if !slices.Contains(access, roleID) {
			access = append(access, roleID)
		}
		if role.notify && !slices.Contains(notified, roleID) {
			notified = append(notified, roleID)
		}
	}
	return access, notified, nil
}

// ticketOverwrites esconde o ticket de toda a gente, exceto do bot, de quem o abriu e dos cargos que o tratam
func ticketOverwrites(guildID, botID, userID snowflake.ID, roles []snowflake.ID) []discord.PermissionOverwrite {
	overwrites := []discord.PermissionOverwrite{
		// O cargo everyone tem o ID do servidor. O que fosse escrito num tópico não era copiado ao fechar o ticket
		discord.RolePermissionOverwrite{RoleID: guildID, Deny: discord.PermissionViewChannel | discord.PermissionCreatePublicThreads | discord.PermissionCreatePrivateThreads},
		// Sem isto, o bot só consegue escrever no ticket se for administrador
		discord.MemberPermissionOverwrite{UserID: botID, Allow: ticketPermissions},
		discord.MemberPermissionOverwrite{UserID: userID, Allow: ticketPermissions},
	}
	for _, roleID := range roles {
		overwrites = append(overwrites, discord.RolePermissionOverwrite{RoleID: roleID, Allow: ticketPermissions})
	}
	return overwrites
}

// initTicketMessage publica o pedido no ticket e avisa quem o abriu, os cargos dados e, com o @here,
// o resto da equipa que está online. O @here só chega a quem vê o ticket.
func initTicketMessage(client *bot.Client, ticket ticketForm, channelID, userID snowflake.ID, roles []snowflake.ID) error {
	// Definimos o embed
	embed := discord.Embed{
		Title:       "Ticket",
		Description: "**Assunto:** " + ticket.subject + "\n\n**Descrição do ticket:**\n" + ticket.description + "\n\n" + "Se já não precisas de ajuda ou se o teu problema foi resolvido, por favor fecha o ticket clicando no botão abaixo.",
		Color:       commands.ColorDefault,
		Footer:      commands.Footer(),
	}

	// Definimos o botão
	button := discord.ButtonComponent{
		Label:    "Fechar Ticket",
		Style:    discord.ButtonStylePrimary,
		CustomID: "ticketCloseButton",
		Emoji: &discord.ComponentEmoji{
			Name: "✅",
		},
	}

	mentions := []string{"@here", discord.UserMention(userID)}
	for _, roleID := range roles {
		mentions = append(mentions, discord.RoleMention(roleID))
	}

	// Agora juntamos embed e button para enviar
	message, err := client.Rest.CreateMessage(channelID, discord.MessageCreate{
		Content: strings.Join(mentions, " "),
		Embeds:  []discord.Embed{embed},
		Components: []discord.LayoutComponent{
			discord.NewActionRow(button),
		},
		AllowedMentions: &discord.AllowedMentions{
			// O texto de quem abre o ticket vai no embed, onde uma menção nunca avisa ninguém
			Parse: []discord.AllowedMentionType{discord.AllowedMentionTypeEveryone},
			Users: []snowflake.ID{userID},
			Roles: append([]snowflake.ID{}, roles...),
		},
	})
	if err != nil {
		return err
	}
	if !message.MentionEveryone {
		log.Warn().Str("channel", channelID.String()).Msg("O @here do ticket não avisou ninguém. Falta ao bot a permissão para mencionar @everyone e @here.")
	}
	return nil
}

// ticketTopicPrefix distingue o tópico escrito pelo bot de um escrito pela equipa
const ticketTopicPrefix = "Ticket do utilizador "

// ticketTopic identifica no canal quem abriu o ticket. O nome não chega, porque o Discord pode
// alterar o nome do canal e a pessoa pode mudar o seu.
func ticketTopic(userID snowflake.ID) string {
	return ticketTopicPrefix + userID.String()
}

func ticketExists(client *bot.Client, guildID snowflake.ID, categoryID *snowflake.ID, user discord.User) (bool, error) {
	channels, err := client.Rest.GetGuildChannels(guildID)
	if err != nil {
		return false, err
	}

	for _, channel := range channels {
		if isTicketOf(channel, user) && sameCategory(channel.ParentID(), categoryID) {
			return true, nil
		}
	}
	return false, nil
}

// isTicketOf indica se o canal é um ticket desta pessoa. Sem o tópico escrito pelo bot, conta o nome.
func isTicketOf(channel discord.GuildChannel, user discord.User) bool {
	messageChannel, ok := channel.(discord.GuildMessageChannel)
	if ok && messageChannel.Topic() != nil && strings.HasPrefix(*messageChannel.Topic(), ticketTopicPrefix) {
		return *messageChannel.Topic() == ticketTopic(user.ID)
	}
	return channel.Name() == "ticket-"+user.Username
}

// sameCategory compara duas categorias, em que nil é um canal sem categoria
func sameCategory(a, b *snowflake.ID) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
