package commands

import (
	"NEEI-DiscordBot/internal/config"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/snowflake/v2"
	"github.com/rs/zerolog/log"
)

func init() {
	AddCommand(func(cfg *config.Config) BotCommand {
		return BotCommand{
			Definition: discord.SlashCommandCreate{
				Name:        "publicar-links",
				Description: "Publica uma secção de links num canal, ou atualiza a que já lá está",
				Options: []discord.ApplicationCommandOption{
					sectionOption("Secção de links a publicar"),
					discord.ApplicationCommandOptionChannel{
						Name:         "canal",
						Description:  "Canal onde a secção será publicada",
						Required:     true,
						ChannelTypes: []discord.ChannelType{discord.ChannelTypeGuildText, discord.ChannelTypeGuildNews},
					},
				},
			},
			Handler:       makePublishLinksHandler(cfg),
			RequiredRoles: linksManagerRoles(cfg),
			Cooldown:      5 * time.Second,
			Ephemeral:     true,
		}
	})
}

// linksManagerRoles são os cargos que podem publicar e editar as secções de links
func linksManagerRoles(cfg *config.Config) []string {
	return []string{cfg.RoleDev, cfg.RoleDirecao, cfg.RolePresiDeptec}
}

// makePublishLinksHandler retorna a função handler para o comando publicar-links
func makePublishLinksHandler(cfg *config.Config) func(*events.ApplicationCommandInteractionCreate) {
	return func(e *events.ApplicationCommandInteractionCreate) {
		data := e.SlashCommandInteractionData()
		key := data.String("secao")
		channelID := data.Snowflake("canal")

		logger := log.With().Str("command", "publicar-links").Str("user", e.User().Username).
			Str("seccao", key).Str("canal", channelID.String()).Logger()

		sections, problem := readSections(e.Client(), cfg)
		if problem != "" {
			ReplyError(e, problem)
			return
		}

		section, ok := sections[key]
		if !ok {
			logger.Warn().Msg("Secção não encontrada no canal de links.")
			ReplyWarning(e, "Secção `"+key+"` não encontrada. Podes criá-la com `/editar-links`.")
			return
		}

		// Sem conseguir ler o canal não sabemos se a secção já lá está, e arriscávamos uma cópia repetida
		published, err := findPublishedSection(e.Client(), channelID, section)
		if err != nil {
			logger.Error().Err(err).Msg("Erro ao ler o canal de destino.")
			ReplyError(e, fmt.Sprintf("Não consegui ler o canal <#%s>. Verifica se o bot tem acesso a ele.", channelID))
			return
		}

		embeds := []discord.Embed{{
			Title:       section.Title,
			Description: section.EmbedDescription(),
			Color:       section.Color,
			Footer:      Footer(),
		}}

		messageID, result := published, "atualizada"
		if published != 0 {
			_, err = e.Client().Rest.UpdateMessage(channelID, published, discord.MessageUpdate{Embeds: &embeds})
		} else {
			var message *discord.Message
			message, err = e.Client().Rest.CreateMessage(channelID, discord.MessageCreate{Embeds: embeds})
			if err == nil {
				messageID, result = message.ID, "publicada"
			}
		}
		if err != nil {
			logger.Error().Err(err).Msg("Erro ao publicar a secção.")
			ReplyError(e, fmt.Sprintf("Não consegui publicar em <#%s>. Verifica se o bot pode enviar mensagens e inserir links nesse canal.", channelID))
			return
		}

		logger.Info().Str("mensagem", messageID.String()).Msg("Secção " + result + " com sucesso.")
		ReplySuccess(e, fmt.Sprintf("Secção **%s** %s em <#%s>. [Ver mensagem](%s)",
			section.Title, result, channelID, linksMessageURL(e, channelID, messageID)))
	}
}

// findPublishedSection procura a cópia mais recente da secção nas últimas 50 mensagens do canal.
// Devolve 0 se o bot ainda não a publicou lá.
func findPublishedSection(client *bot.Client, channelID snowflake.ID, section LinkSection) (snowflake.ID, error) {
	messages, err := client.Rest.GetMessages(channelID, 0, 0, 0, 50)
	if err != nil {
		return 0, err
	}
	for _, message := range messages {
		if message.Author.ID == client.ApplicationID && slices.ContainsFunc(message.Embeds, func(embed discord.Embed) bool {
			// Um anúncio do /echo pode ter o mesmo título, mas não começa pela descrição da secção
			return embed.Title == section.Title && strings.HasPrefix(embed.Description, section.Description)
		}) {
			return message.ID, nil
		}
	}
	return 0, nil
}

// linksMessageURL devolve o endereço de uma mensagem deste servidor
func linksMessageURL(e Interaction, channelID, messageID snowflake.ID) string {
	return fmt.Sprintf(discord.MessageURLFmt, e.GuildID(), channelID, messageID)
}
