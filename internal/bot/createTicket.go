package bot

import (
	"NEEI-DiscordBot/internal/commands"
	"NEEI-DiscordBot/internal/config"
	"fmt"

	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/snowflake/v2"
	"github.com/rs/zerolog/log"
)

// ticketPermissions é o que pode fazer num ticket quem tem acesso a ele
const ticketPermissions = discord.PermissionViewChannel | discord.PermissionSendMessages | discord.PermissionReadMessageHistory

func createTicket(e *events.ModalSubmitInteractionCreate, description string, categoryID *snowflake.ID, cfg *config.Config) {
	client := e.Client()
	guildID := *e.GuildID()
	userName := e.User().Username

	exists, err := ticketExists(client, guildID, categoryID, userName)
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

	overwrites, err := ticketOverwrites(guildID, e.User().ID, cfg)
	if err != nil {
		log.Error().Err(err).Str("component", "createTicket").Msg("Erro ao definir permissões do ticket.")
		commands.EditDeferredResponse(e, "Ocorreu um erro ao criar o ticket. Por favor tenta novamente mais tarde.")
		return
	}

	newChannel := discord.GuildTextChannelCreate{
		Name:                 "ticket-" + userName,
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

// ticketOverwrites esconde o ticket de toda a gente, exceto de quem o abriu e dos cargos que o tratam
func ticketOverwrites(guildID, userID snowflake.ID, cfg *config.Config) ([]discord.PermissionOverwrite, error) {
	overwrites := []discord.PermissionOverwrite{
		// O cargo everyone tem o ID do servidor
		discord.RolePermissionOverwrite{RoleID: guildID, Deny: discord.PermissionViewChannel},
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

func ticketExists(client *bot.Client, guildID snowflake.ID, categoryID *snowflake.ID, userName string) (bool, error) {
	channels, err := client.Rest.GetGuildChannels(guildID)
	if err != nil {
		return false, err
	}

	ticketName := "ticket-" + userName
	for _, channel := range channels {
		if channel.Name() == ticketName && sameCategory(channel.ParentID(), categoryID) {
			return true, nil
		}
	}
	return false, nil
}

// sameCategory compara duas categorias, em que nil é um canal sem categoria
func sameCategory(a, b *snowflake.ID) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
