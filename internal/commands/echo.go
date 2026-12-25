package commands

import (
	"NEEI-DiscordBot/internal/config"
	"strings"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/omit"
	"github.com/disgoorg/snowflake/v2"
	"github.com/rs/zerolog/log"
)

// Automaticamente registamos o comando e especificamos os dados e restrições
func init() {
	AddCommand(func(cfg *config.Config) BotCommand {
		return BotCommand{
			Definition: discord.SlashCommandCreate{
				Name:        "echo",
				Description: "Publica uma mensagem ou um anúncio em nome do bot",
				Options: []discord.ApplicationCommandOption{
					discord.ApplicationCommandOptionString{
						Name: "texto", Description: "Texto a publicar. Sem ele, abre um formulário para criar um anúncio",
						MaxLength: omit.Ptr(2000),
					},
				},
			},
			Handler:       echoHandler,
			RequiredRoles: echoRoles(cfg),
			Cooldown:      5 * time.Second,
			// Só sem texto é que abre o formulário. Com texto, é o próprio handler que confirma a interação
			OpensModal: true,
		}
	})
	AddModal("echoModal", previewAnnouncement)
	AddComponent("echoPublish", publishAnnouncement)
}

func echoRoles(cfg *config.Config) []string {
	return []string{cfg.RoleDev, cfg.RoleDirecao, cfg.RolePresiDeptec, cfg.RoleVicePresiDeptec}
}

// echoHandler contém a lógica do comando
func echoHandler(e *events.ApplicationCommandInteractionCreate) {

	// Guardamos a mensagem para o bot enviar
	msg, ok := e.SlashCommandInteractionData().OptString("texto")
	if !ok {
		openAnnouncementModal(e)
		return
	}

	if DeferResponse(e, true) != nil {
		return
	}
	if err := sendEcho(msg, e); err != nil {
		log.Error().Err(err).Str("channel", e.Channel().ID().String()).Msg("Erro ao enviar mensagem do /echo.")
		ReplyError(e, "ERRO: Falha ao enviar mensagem.")
		return
	}
	ReplySuccess(e, "Mensagem enviada com sucesso.")

}

func sendEcho(msg string, e *events.ApplicationCommandInteractionCreate) error {

	mentions, err := echoMentions(e, msg)
	if err != nil {
		return err
	}
	_, err = e.Client().Rest.CreateMessage(e.Channel().ID(), discord.MessageCreate{
		Content:         msg,
		AllowedMentions: mentions,
	})
	return err
}

// echoMentions impede que o /echo mencione toda a gente ou um cargo em nome de quem não o pode fazer.
// Sem isto, contam as permissões do bot. Com nil, o disgo deixa passar todas as menções.
func echoMentions(e *events.ApplicationCommandInteractionCreate, msg string) (*discord.AllowedMentions, error) {
	author := e.Member().Permissions
	if author.Has(discord.PermissionAdministrator) || author.Has(discord.PermissionMentionEveryone) {
		return nil, nil
	}

	// Toda a gente pode mencionar os cargos marcados como mencionáveis
	mentionable := []snowflake.ID{}
	if strings.Contains(msg, "<@&") {
		roles, err := e.Client().Rest.GetRoles(*e.GuildID())
		if err != nil {
			return nil, err
		}
		for _, role := range roles {
			// O Discord só aceita 100 cargos, por isso enviamos apenas os que estão no texto
			if role.Mentionable && strings.Contains(msg, role.Mention()) {
				mentionable = append(mentionable, role.ID)
			}
		}
	}
	return &discord.AllowedMentions{
		Parse: []discord.AllowedMentionType{discord.AllowedMentionTypeUsers},
		Roles: mentionable,
		Users: []snowflake.ID{},
	}, nil
}

// openAnnouncementModal mostra o formulário para escrever um anúncio
func openAnnouncementModal(e *events.ApplicationCommandInteractionCreate) {
	err := e.Modal(discord.ModalCreate{
		CustomID: "echoModal",
		Title:    "Criar anúncio",
		Components: []discord.LayoutComponent{
			discord.NewLabel("Título (opcional)", discord.TextInputComponent{
				CustomID: "title", Style: discord.TextInputStyleShort, MaxLength: 256,
			}),
			discord.NewLabel("Texto", discord.TextInputComponent{
				CustomID: "text", Style: discord.TextInputStyleParagraph, Required: true, MaxLength: 4000,
			}),
			discord.NewLabel("Cor (opcional)", discord.NewColorPicker("color")),
		},
	})
	if err != nil {
		log.Error().Err(err).Msg("Erro ao abrir o formulário do /echo.")
	}
}

// announcementButtons são os botões da pré-visualização
func announcementButtons() []discord.LayoutComponent {
	return []discord.LayoutComponent{
		discord.NewActionRow(discord.NewSuccessButton("Publicar", "echoPublish"), CancelButton()),
	}
}

// previewAnnouncement mostra o anúncio só a quem o escreveu, para confirmar antes de publicar
func previewAnnouncement(e *events.ModalSubmitInteractionCreate, _ *config.Config, _ string) {
	color, ok := e.Data.OptColor("color")
	if !ok {
		color = ColorDefault
	}
	err := e.CreateMessage(discord.MessageCreate{
		Embeds: []discord.Embed{{
			Title:       e.Data.Text("title"),
			Description: e.Data.Text("text"),
			Color:       color,
			Footer:      Footer(),
		}},
		Components: announcementButtons(),
		Flags:      discord.MessageFlagEphemeral,
	})
	if err != nil {
		log.Error().Err(err).Msg("Erro ao mostrar a pré-visualização do anúncio.")
	}
}

// publishAnnouncement publica no canal o embed da pré-visualização
func publishAnnouncement(e *events.ComponentInteractionCreate, cfg *config.Config, _ string) {
	// A pessoa pode ter perdido o cargo com a pré-visualização aberta
	if !HasRole(e.Member(), echoRoles(cfg)) {
		SendEphemeral(e, "Acesso restrito aos cargos autorizados.")
		return
	}
	if len(e.Message.Embeds) == 0 {
		SendEphemeral(e, "A pré-visualização já não está disponível. Usa o `/echo` novamente.")
		return
	}
	preview := e.Message.Embeds[0]

	// Retirar os botões confirma a interação e evita que um segundo clique publique outra vez
	content := ""
	if err := e.UpdateMessage(discord.MessageUpdate{Content: &content, Components: &[]discord.LayoutComponent{}}); err != nil {
		log.Error().Err(err).Msg("Erro ao confirmar a publicação do anúncio.")
		return
	}

	_, err := e.Client().Rest.CreateMessage(e.Channel().ID(), discord.MessageCreate{
		Embeds: []discord.Embed{{
			Title:       preview.Title,
			Description: preview.Description,
			Color:       preview.Color,
			Footer:      Footer(),
		}},
	})
	if err != nil {
		log.Error().Err(err).Str("channel", e.Channel().ID().String()).Msg("Erro ao publicar anúncio.")

		// Mantemos a pré-visualização, para o texto não se perder
		content = "❌ Não consegui publicar o anúncio. Verifica as permissões do bot neste canal e tenta novamente."
		buttons := announcementButtons()
		_, err = e.Client().Rest.UpdateInteractionResponse(e.ApplicationID(), e.Token(), discord.MessageUpdate{Content: &content, Components: &buttons})
		if err != nil {
			log.Error().Err(err).Msg("Erro ao editar a pré-visualização do anúncio.")
		}
		return
	}
	ReplySuccess(e, "Anúncio publicado com sucesso.")
}
