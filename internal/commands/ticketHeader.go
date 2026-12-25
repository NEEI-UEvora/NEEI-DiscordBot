package commands

import (
	"NEEI-DiscordBot/internal/config"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/rs/zerolog/log"
)

// Texto sugerido no formulário
const (
	ticketHeaderTitle = "Criar Ticket"
	ticketHeaderText  = "Precisas de ajuda, queres sugerir ou reportar alguma coisa? Clica no botão abaixo e entramos em contacto contigo assim que possível! \n\n **Lembra-te que uma resposta pode demorar até 48h!** \n\n ⚠️ Esta funcionalidade é apenas para suporte, por favor não abusem."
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
			RequiredRoles: ticketHeaderRoles(cfg),
			Cooldown:      5 * time.Second,
			OpensModal:    true,
		}

	})
	AddModal("ticketHeaderModal", submitTicketHeader)
}

func ticketHeaderRoles(cfg *config.Config) []string {
	return []string{cfg.RoleDev, cfg.RoleDirecao, cfg.RolePresiApe, cfg.RolePresiDeptec}
}

// ticketHeaderHandler mostra o formulário com o texto da mensagem, já preenchido
func ticketHeaderHandler(e *events.ApplicationCommandInteractionCreate) {
	// Um tópico pode ser arquivado e só o vê quem o encontra, por isso não serve para receber pedidos
	if _, isThread := e.Channel().MessageChannel.(discord.GuildThread); isThread {
		SendEphemeral(e, "Não é possível criar tickets a partir de um tópico. Usa o `/ticketheader` num canal de texto.")
		return
	}

	err := e.Modal(discord.ModalCreate{
		CustomID: "ticketHeaderModal",
		Title:    "Mensagem dos tickets",
		Components: []discord.LayoutComponent{
			discord.NewLabel("Título", discord.TextInputComponent{
				CustomID: "title", Style: discord.TextInputStyleShort, Required: true, MaxLength: 256, Value: ticketHeaderTitle,
			}),
			discord.NewLabel("Texto", discord.TextInputComponent{
				CustomID: "text", Style: discord.TextInputStyleParagraph, Required: true, MaxLength: 4000, Value: ticketHeaderText,
			}),
		},
	})
	if err != nil {
		log.Error().Err(err).Msg("Erro ao abrir o formulário do header de tickets.")
	}
}

// submitTicketHeader publica a mensagem com o botão no canal onde o comando foi usado
func submitTicketHeader(e *events.ModalSubmitInteractionCreate, cfg *config.Config, _ string) {
	if DeferResponse(e, true) != nil {
		return
	}
	title, text := e.Data.Text("title"), e.Data.Text("text")

	// A pessoa pode ter perdido o cargo com o formulário aberto
	if !HasRole(e.Member(), ticketHeaderRoles(cfg)) {
		replyWithText(e, ColorError, "Acesso restrito aos cargos autorizados. O teu texto está em baixo, para o copiares.", title, text)
		return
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
		Embeds: []discord.Embed{{
			Title:       title,
			Description: text,
			Color:       ColorDefault,
			Footer:      Footer(),
		}},
		Components: []discord.LayoutComponent{
			discord.NewActionRow(button),
		},
	})
	if err != nil {
		log.Error().Err(err).Str("channel", e.Channel().ID().String()).Msg("Erro ao enviar header de tickets.")
		replyWithText(e, ColorError, "❌ Erro ao criar o header. Verifica se o bot pode enviar mensagens neste canal. O teu texto está em baixo, para o copiares.", title, text)
		return
	}

	ReplySuccess(e, "Header criado com sucesso!")
}
