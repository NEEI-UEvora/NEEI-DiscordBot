package commands

import (
	"NEEI-DiscordBot/internal/config"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/omit"
	"github.com/rs/zerolog/log"
)

func init() {
	AddCommand(func(cfg *config.Config) BotCommand {
		return BotCommand{
			Definition: discord.SlashCommandCreate{
				Name:        "webhookmsg",
				Description: "Envia uma secção de links úteis para um canal específico",
				Options: []discord.ApplicationCommandOption{
					discord.ApplicationCommandOptionString{
						Name:        "secao",
						Description: "Secção de links a enviar",
						Required:    true,
						Choices: []discord.ApplicationCommandOptionChoiceString{
							{Name: "Links Úteis", Value: "links-uteis"},
							{Name: "Drives de Resumos", Value: "drives-resumos"},
							{Name: "Recursos Genéricos de Informática", Value: "genericos"},
							{Name: "Redes Sociais do NEEI", Value: "redes-sociais"},
						},
					},
					discord.ApplicationCommandOptionChannel{
						Name:        "canal",
						Description: "Canal onde a mensagem do webhook será enviada",
						Required:    true,
					},
				},
			},
			Handler:       makeWebhookmsgHandler(cfg),
			RequiredRoles: []string{cfg.RoleDev, cfg.RoleDirecao, cfg.RolePresiDeptec},
			Cooldown:      5 * time.Second,
			Ephemeral:     true,
		}
	})
}

// makeWebhookmsgHandler retorna a função handler para o comando webhookmsg
func makeWebhookmsgHandler(cfg *config.Config) func(*events.ApplicationCommandInteractionCreate) {
	return func(e *events.ApplicationCommandInteractionCreate) {

		// Criamos um logger para o comando
		logger := log.With().Str("command", "webhookmsg").Str("user", e.User().Username).Logger()

		// Trata a logica de opções do comando, visiveis no discord, e guarda os valores em variáveis
		data := e.SlashCommandInteractionData()
		seccao := data.String("secao")
		canalID := data.Snowflake("canal")

		if cfg.LinksChannelID == "" {
			logger.Warn().Msg("LINKS_CHANNEL_ID não configurado.")
			EditDeferredResponse(e, "❌ Canal de links não configurado. Adiciona `LINKS_CHANNEL_ID` ao `local.env`.")
			return
		}

		// Lê as mensagens do canal de links para extrair as secções e os links (max 20 mensagens)
		messages, err := ReadLinksChannel(e.Client(), cfg)
		if err != nil {
			// Corresponde com feedback de erro caso haja algum problema a ler as mensagens do canal e regista o erro no logger
			logger.Error().Err(err).Msg("Erro ao ler o canal de links.")
			EditDeferredResponse(e, "❌ Erro ao ler o canal de links: "+err.Error())
			return
		}

		// Extrai as secções e os links das mensagens do canal, e procura a secção selecionada pelo utilizador
		sections := ParseLinksFromMessages(messages)
		section, ok := sections[seccao]
		// Corresponde com feedback de erro caso a secção selecionada não seja encontrada
		if !ok {
			logger.Warn().Str("seccao", seccao).Msg("Secção não encontrada no canal de links.")
			EditDeferredResponse(e, "❌ Secção `"+seccao+"` não encontrada. Verifica se existe uma mensagem com `SECCAO: "+seccao+"`.")
			return
		}

		// Formata os links da secção para o formato de embed do Discord e cria o embed com a secção e os links e envia para o canal selecionado
		linksValue := ""
		for _, link := range section.Links {
			linksValue += "[" + link.Name + "](" + link.URL + ")\n"
		}

		embed := discord.Embed{
			Title:       section.Title,
			Description: section.Description,
			Color:       section.Color,
			Fields: []discord.EmbedField{
				{Name: "Links", Value: linksValue, Inline: omit.Ptr(false)},
			},
			Footer: &discord.EmbedFooter{
				Text: "Núcleo de Estudantes de Engenharia Informática da Universidade de Évora",
			},
		}

		// Envia o embed para o canal selecionado e corresponde com feedback de sucesso ou erro
		_, err = e.Client().Rest.CreateMessage(canalID, discord.MessageCreate{Embeds: []discord.Embed{embed}})
		if err != nil {
			logger.Error().Err(err).Str("canal", canalID.String()).Msg("Erro ao enviar embed.")
			EditDeferredResponse(e, "❌ Erro ao enviar a mensagem: "+err.Error())
			return
		}

		// Feedback de sucesso
		logger.Info().Str("seccao", seccao).Str("canal", canalID.String()).Msg("Embed enviado com sucesso.")
		EditDeferredResponse(e, "✅ Secção **"+section.Title+"** enviada com sucesso em <#"+canalID.String()+">!")
	}
}
