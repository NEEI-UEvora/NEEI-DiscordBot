package bot

import (
	"NEEI-DiscordBot/internal/commands"
	"NEEI-DiscordBot/internal/config"
	"fmt"
	"strings"
	"sync"

	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/omit"
	"github.com/disgoorg/snowflake/v2"
	"github.com/rs/zerolog/log"
)

// ticketPermissions é o que pode fazer num ticket quem tem acesso a ele
const ticketPermissions = discord.PermissionViewChannel | discord.PermissionSendMessages | discord.PermissionReadMessageHistory

func init() {
	commands.AddComponent("ticketCreateButton", openTicketModal)
	commands.AddComponent("ticketCloseButton", closeTicket)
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
	err := e.Modal(discord.ModalCreate{
		CustomID: "ticketCreationModal",
		Title:    "Criar Ticket",
		Components: []discord.LayoutComponent{
			discord.NewLabel("Descreva o seu problema:", input),
		},
	})
	if err != nil {
		log.Error().Err(err).Msg("Erro ao abrir modal de criação de ticket.")
	}
}

// closeTicket apaga o canal do ticket
func closeTicket(e *events.ComponentInteractionCreate, _ *config.Config, _ string) {
	err := e.Client().Rest.DeleteChannel(e.Channel().ID())
	if err != nil {
		log.Error().Err(err).Msg("Erro ao fechar ticket.")
		commands.SendEphemeral(e, "Erro interno do bot.")
		return
	}

	log.Info().Str("channel_id", e.Channel().ID().String()).Msg("Ticket fechado.")
}

// submitTicket abre o ticket com a descrição do formulário
func submitTicket(e *events.ModalSubmitInteractionCreate, cfg *config.Config, _ string) {
	if err := commands.DeferResponse(e, true); err != nil {
		return
	}

	description := e.Data.Text("ticketReason")

	channel, err := e.Client().Rest.GetChannel(e.Channel().ID())
	if err != nil {
		log.Error().Err(err).Msg("Erro ao obter canal para ticket.")
		commands.EditDeferredResponse(e, "Erro interno do bot.")
		return
	}

	// O ticket fica na categoria do canal onde está o botão
	var categoryID *snowflake.ID
	if guildChannel, ok := channel.(discord.GuildChannel); ok {
		categoryID = guildChannel.ParentID()
	}

	createTicket(e, description, categoryID, cfg)
}

// ticketMutex impede que dois formulários enviados ao mesmo tempo abram dois tickets
var ticketMutex sync.Mutex

func createTicket(e *events.ModalSubmitInteractionCreate, description string, categoryID *snowflake.ID, cfg *config.Config) {
	client := e.Client()
	guildID := *e.GuildID()
	userName := e.User().Username

	ticketMutex.Lock()
	defer ticketMutex.Unlock()

	exists, err := ticketExists(client, guildID, categoryID, e.User())
	if err != nil {
		log.Error().Err(err).Str("component", "createTicket").Msg("Erro ao verificar existência de ticket.")
		commands.EditDeferredResponse(e, "Erro interno do bot, tente novamente mais tarde.")
		return
	}

	if exists {
		log.Info().Str("user", userName).Msg("Utilizador tentou criar um ticket, mas já existe um aberto.")
		commands.EditDeferredResponse(e, "Já tens um ticket aberto. Por favor fecha o ticket atual antes de abrir um novo.")
		return
	}

	overwrites, err := ticketOverwrites(guildID, client.ApplicationID, e.User().ID, cfg)
	if err != nil {
		log.Error().Err(err).Str("component", "createTicket").Msg("Erro ao definir permissões do ticket.")
		commands.EditDeferredResponse(e, "Ocorreu um erro ao criar o ticket. Por favor tenta novamente mais tarde.")
		return
	}

	newChannel := discord.GuildTextChannelCreate{
		Name:                 "ticket-" + userName,
		Topic:                ticketTopic(e.User().ID),
		PermissionOverwrites: overwrites,
	}
	if categoryID != nil {
		newChannel.ParentID = *categoryID
	}

	channel, err := client.Rest.CreateGuildChannel(guildID, newChannel)
	if err != nil {
		log.Error().Err(err).Str("component", "createTicket").Msg("Erro ao criar canal de ticket.")
		commands.EditDeferredResponse(e, "Ocorreu um erro ao criar o ticket. Por favor tenta novamente mais tarde.")
		return
	}

	commands.EditDeferredResponse(e, "Ticket criado com sucesso! Dirige-te ao canal "+channel.Mention()+".")
	initTicketMessage(client, description, channel.ID())
	log.Info().Str("channel", channel.ID().String()).Msg("Canal de ticket criado com sucesso!")
}

// ticketOverwrites esconde o ticket de toda a gente, exceto do bot, de quem o abriu e dos cargos que o tratam
func ticketOverwrites(guildID, botID, userID snowflake.ID, cfg *config.Config) ([]discord.PermissionOverwrite, error) {
	overwrites := []discord.PermissionOverwrite{
		// O cargo everyone tem o ID do servidor
		discord.RolePermissionOverwrite{RoleID: guildID, Deny: discord.PermissionViewChannel},
		// Sem isto, o bot só consegue escrever no ticket se for administrador
		discord.MemberPermissionOverwrite{UserID: botID, Allow: ticketPermissions},
		discord.MemberPermissionOverwrite{UserID: userID, Allow: ticketPermissions},
	}

	// TODO: Decidir que roles vão ter acesso a estes canais, provavelmente APE, TEC, DIR
	for _, role := range []string{cfg.RoleDev, cfg.RoleDirecao, cfg.RolePresiApe, cfg.RoleVicePresiApe} {
		roleID, err := snowflake.Parse(role)
		if err != nil {
			return nil, fmt.Errorf("ID de cargo inválido %q: %w", role, err)
		}
		overwrites = append(overwrites, discord.RolePermissionOverwrite{RoleID: roleID, Allow: ticketPermissions})
	}
	return overwrites, nil
}

func initTicketMessage(client *bot.Client, description string, channelID snowflake.ID) {
	// Definimos o embed
	embed := discord.Embed{
		Title:       "Ticket",
		Description: "**Descrição do ticket:**\n" + description + "\n\n" + "Se já não precisas de ajuda ou se o teu problema foi resolvido, por favor fecha o ticket clicando no botão abaixo.",
		Color:       0xffffff,
		Footer: &discord.EmbedFooter{
			Text:    "Núcleo de Estudantes de Engenharia Informática",
			IconURL: "https://www.cm-evora.pt/wp-content/uploads/2021/09/NEEI.jpg",
		},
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

	// Agora juntamos embed e button para enviar
	_, err := client.Rest.CreateMessage(channelID, discord.MessageCreate{
		Content: "@here",
		Embeds:  []discord.Embed{embed},
		Components: []discord.LayoutComponent{
			discord.NewActionRow(button),
		},
	})
	if err != nil {
		log.Error().Err(err).Str("channel", channelID.String()).Msg("Erro ao enviar mensagem inicial do ticket.")
	}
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
