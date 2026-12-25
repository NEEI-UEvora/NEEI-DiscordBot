package commands

import (
	"NEEI-DiscordBot/internal/config"
	"fmt"
	"slices"
	"time"

	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"
	"github.com/rs/zerolog/log"
)

// linksMenuID é o CustomID do menu do /links
const linksMenuID = "links"

// msgNoSections é a resposta quando o canal de links não tem nenhuma secção
const msgNoSections = "Nenhuma secção encontrada. Verifica o canal de links."

func init() {
	AddCommand(func(cfg *config.Config) BotCommand {
		return BotCommand{
			Definition: discord.SlashCommandCreate{
				Name:        "links",
				Description: "Mostra as secções de links úteis do NEEI-UÉ",
			},
			Handler:       makeLinksHandler(cfg),
			RequiredRoles: nil,
			Cooldown:      5 * time.Second,
			Ephemeral:     true,
		}
	})
	AddComponent(linksMenuID, chooseLinksSection)
}

// makeLinksHandler retorna o handler para o comando links
func makeLinksHandler(cfg *config.Config) func(*events.ApplicationCommandInteractionCreate) {
	return func(e *events.ApplicationCommandInteractionCreate) {
		showLinksSection(e, cfg, "")
	}
}

// chooseLinksSection mostra a secção escolhida no menu
func chooseLinksSection(e *events.ComponentInteractionCreate, cfg *config.Config, _ string) {
	// Ler o canal pode demorar mais do que os 3 segundos que o Discord dá para responder
	if err := e.DeferUpdateMessage(); err != nil {
		log.Error().Err(err).Str("command", "links").Msg("Erro ao confirmar a escolha da secção.")
		return
	}

	data, ok := e.Data.(discord.StringSelectMenuInteractionData)
	if !ok || len(data.Values) == 0 {
		log.Warn().Str("command", "links").Msg("Menu de links recebido sem uma secção escolhida.")
		return
	}
	showLinksSection(e, cfg, data.Values[0])
}

// showLinksSection mostra uma secção e o menu na resposta já deferida. Sem uma chave, mostra a primeira.
func showLinksSection(e Interaction, cfg *config.Config, key string) {
	logger := log.With().Str("command", "links").Str("user", e.User().Username).Logger()

	sections, problem := readSections(e.Client(), cfg)
	if problem != "" {
		ReplyError(e, problem)
		return
	}

	keys := GetOrderedSectionKeys(sections)
	if len(keys) == 0 {
		logger.Warn().Msg("Nenhuma secção encontrada no canal de links.")
		ReplyWarning(e, msgNoSections)
		return
	}

	// O canal pode ter mudado desde que o menu foi enviado
	notice := ""
	index := max(slices.Index(keys, key), 0)
	if key != "" && keys[index] != key {
		notice = "Essa secção já não está disponível. Estas são as que existem agora."
	}

	embed := BuildLinksEmbed(sections, keys, index)
	components := BuildLinksComponents(keys, index)
	_, err := e.Client().Rest.UpdateInteractionResponse(e.ApplicationID(), e.Token(), discord.MessageUpdate{
		Content:    &notice, // vazio, apaga o aviso de uma escolha anterior
		Embeds:     &[]discord.Embed{embed},
		Components: &components,
	})
	if err != nil {
		logger.Error().Err(err).Msg("Erro ao enviar embed de links.")
		ReplyError(e, "Erro ao mostrar os links.")
		return
	}

	logger.Info().Str("seccao", keys[index]).Msg("Secção de links mostrada com sucesso.")
}

// readSections lê as secções do canal de links. Se não conseguir, devolve a mensagem a mostrar.
func readSections(client *bot.Client, cfg *config.Config, opts ...rest.RequestOpt) (sections map[string]LinkSection, problem string) {
	if cfg.LinksChannelID == "" {
		log.Warn().Msg("LINKS_CHANNEL_ID não configurado.")
		return nil, "Canal de links não configurado. Falta a variável `LINKS_CHANNEL_ID`."
	}

	messages, err := ReadLinksChannel(client, cfg, opts...)
	if err != nil {
		log.Error().Err(err).Msg("Erro ao ler o canal de links.")
		return nil, "Erro ao ler o canal de links: " + err.Error()
	}
	return ParseLinksFromMessages(messages), ""
}

// ReadLinksChannel lê as últimas 20 mensagens do canal de links
func ReadLinksChannel(client *bot.Client, cfg *config.Config, opts ...rest.RequestOpt) ([]discord.Message, error) {
	channelID, err := snowflake.Parse(cfg.LinksChannelID)
	if err != nil {
		return nil, fmt.Errorf("LINKS_CHANNEL_ID inválido: %w", err)
	}
	return client.Rest.GetMessages(channelID, 0, 0, 0, 20, opts...)
}

// GetOrderedSectionKeys devolve as chaves das secções encontradas, pela ordem de Sections
func GetOrderedSectionKeys(sections map[string]LinkSection) []string {
	var keys []string
	for _, section := range Sections {
		if _, ok := sections[section.Key]; ok {
			keys = append(keys, section.Key)
		}
	}
	return keys
}

// BuildLinksEmbed constrói o embed para a secção no índice dado
func BuildLinksEmbed(sections map[string]LinkSection, keys []string, index int) discord.Embed {
	section := sections[keys[index]]

	// Cria o embed com a secção e os links
	return discord.Embed{
		Title:       section.Title,
		Description: section.EmbedDescription(),
		Color:       section.Color,
		Footer: &discord.EmbedFooter{
			Text: fmt.Sprintf("Secção %d de %d — Núcleo de Estudantes de Engenharia Informática da Universidade de Évora", index+1, len(keys)),
		},
	}
}

// BuildLinksComponents constrói o menu com as secções, com a atual já escolhida
func BuildLinksComponents(keys []string, index int) []discord.LayoutComponent {
	options := make([]discord.StringSelectMenuOption, len(keys))
	for i, key := range keys {
		section, _ := FindSection(key)
		options[i] = discord.StringSelectMenuOption{Label: section.Title, Value: key, Default: i == index}
	}
	return []discord.LayoutComponent{
		discord.NewActionRow(discord.StringSelectMenuComponent{
			CustomID:    linksMenuID,
			Placeholder: "Escolhe uma secção",
			Options:     options,
		}),
	}
}
