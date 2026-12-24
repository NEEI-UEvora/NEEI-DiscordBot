package commands

import (
	"NEEI-DiscordBot/internal/config"
	"time"

	"github.com/bwmarrin/discordgo"
	"github.com/rs/zerolog/log"
)

func init() {
	AddCommand(func(cfg *config.Config) BotCommand {
		return BotCommand{

			Definition: &discordgo.ApplicationCommand{
				Name:        "ticketheader",
				Description: "Cria a mensagem que contém o botão para criar um ticket.",
				Options:     []*discordgo.ApplicationCommandOption{},
			},
			Handler:       ticketHeaderHandler,
			RequiredRoles: []string{cfg.RoleDev, cfg.RoleDirecao, cfg.RolePresiApe, cfg.RolePresiDeptec},
			Cooldown:      5 * time.Second,
			Ephemeral:     true,
		}

	})
}

func ticketHeaderHandler(s *discordgo.Session, i *discordgo.InteractionCreate) {

	// Definimos o embed
	embed := &discordgo.MessageEmbed{
		Title:       "Criar Ticket",
		Description: "Precisas de ajuda, queres sugerir ou reportar alguma coisa? Clica no botão abaixo e entramos em contacto contigo assim que possível! \n\n **Lembra-te que uma resposta pode demorar até 48h!** \n\n ⚠️ Esta funcionalidade é apenas para suporte, por favor não abusem.",
		Color:       0xffffff,
		Footer: &discordgo.MessageEmbedFooter{
			Text:    "Núcleo de Estudantes de Engenharia Informática",
			IconURL: "https://www.cm-evora.pt/wp-content/uploads/2021/09/NEEI.jpg",
		},
	}

	// Definimos o botão
	button := discordgo.Button{
		Label:    "Criar Ticket",
		Style:    discordgo.PrimaryButton,
		CustomID: "ticketCreateButton",
		Emoji: &discordgo.ComponentEmoji{
			Name: "💌",
		},
	}

	// Agora juntamos embed e button para enviar
	_, err := s.ChannelMessageSendComplex(i.ChannelID, &discordgo.MessageSend{
		Embeds: []*discordgo.MessageEmbed{embed},
		Components: []discordgo.MessageComponent{
			discordgo.ActionsRow{
				Components: []discordgo.MessageComponent{button},
			},
		},
	})
	if err != nil {
		log.Error().Err(err).Str("channel", i.ChannelID).Msg("Erro ao enviar header de tickets.")
		EditDeferredResponse(s, i, "❌ Erro ao criar o header.")
		return
	}

	EditDeferredResponse(s, i, "Header criado com sucesso!")
}
