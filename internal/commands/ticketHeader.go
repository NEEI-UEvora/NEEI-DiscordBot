package commands

import (
	"NEEI-DiscordBot/internal/config"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/rs/zerolog/log"
)

func init() {
	AddCommand(func(cfg *config.Config) BotCommand {
		return BotCommand{

			Definition: discord.SlashCommandCreate{
				Name:        "ticketheader",
				Description: "Cria a mensagem que contém o botão para criar um ticket.",
				Options:     []discord.ApplicationCommandOption{},
			},
			Handler:       ticketHeaderHandler,
			RequiredRoles: []string{cfg.RoleDev, cfg.RoleDirecao, cfg.RolePresiApe, cfg.RolePresiDeptec},
			Cooldown:      5 * time.Second,
			Ephemeral:     true,
		}

	})
}

func ticketHeaderHandler(e *events.ApplicationCommandInteractionCreate) {

	// Definimos o embed
	embed := discord.Embed{
		Title:       "Criar Ticket",
		Description: "Precisas de ajuda, queres sugerir ou reportar alguma coisa? Clica no botão abaixo e entramos em contacto contigo assim que possível! \n\n **Lembra-te que uma resposta pode demorar até 48h!** \n\n ⚠️ Esta funcionalidade é apenas para suporte, por favor não abusem.",
		Color:       0xffffff,
		Footer: &discord.EmbedFooter{
			Text:    "Núcleo de Estudantes de Engenharia Informática",
			IconURL: "https://www.cm-evora.pt/wp-content/uploads/2021/09/NEEI.jpg",
		},
	}

	// Definimos o botão
	button := discord.ButtonComponent{
		Label:    "Criar Ticket",
		Style:    discord.ButtonStylePrimary,
		CustomID: "ticketCreateButton",
		Emoji: &discord.ComponentEmoji{
			Name: "💌",
		},
	}

	// Agora juntamos embed e button para enviar
	_, err := e.Client().Rest.CreateMessage(e.Channel().ID(), discord.MessageCreate{
		Embeds: []discord.Embed{embed},
		Components: []discord.LayoutComponent{
			discord.NewActionRow(button),
		},
	})
	if err != nil {
		log.Error().Err(err).Str("channel", e.Channel().ID().String()).Msg("Erro ao enviar header de tickets.")
		EditDeferredResponse(e, "❌ Erro ao criar o header.")
		return
	}

	EditDeferredResponse(e, "Header criado com sucesso!")
}
