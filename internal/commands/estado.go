package commands

import (
	"NEEI-DiscordBot/internal/config"
	"fmt"
	"strings"
	"time"

	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/rs/zerolog/log"
)

// startedAt é o momento em que o bot arrancou
var startedAt = time.Now()

// Automaticamente registamos o comando e especificamos os dados e restrições
func init() {
	AddCommand(func(cfg *config.Config) BotCommand {
		return BotCommand{

			Definition: discord.SlashCommandCreate{
				Name:        "estado",
				Description: "Mostra se o bot está bem ligado e configurado",
				Options:     []discord.ApplicationCommandOption{},
			},
			Handler:       func(e *events.ApplicationCommandInteractionCreate) { estadoHandler(e, cfg) },
			RequiredRoles: []string{cfg.RoleDev, cfg.RoleDirecao},
			Cooldown:      0 * time.Second,
			Ephemeral:     true,
		}
	})
}

// estadoHandler contém a lógica do comando
func estadoHandler(e *events.ApplicationCommandInteractionCreate, cfg *config.Config) {
	color, settings := ColorSuccess, "Está tudo configurado."
	if missing := missingSettings(cfg); len(missing) > 0 {
		color, settings = ColorWarning, "**Configurações em falta:**\n"+strings.Join(missing, "\n")
	}

	content := ""
	_, err := e.Client().Rest.UpdateInteractionResponse(e.ApplicationID(), e.Token(), discord.MessageUpdate{
		Content: &content,
		Embeds: &[]discord.Embed{{
			Title:       "Estado do bot",
			Description: settings,
			Color:       color,
			Fields: []discord.EmbedField{
				{Name: "Latência", Value: latencyText(e.Client())},
				{Name: "Ligado", Value: fmt.Sprintf("<t:%d:R>", startedAt.Unix())},
			},
		}},
	})
	if err != nil {
		log.Error().Err(err).Msg("Erro ao mostrar o estado do bot.")
	}
}

// latencyText mostra o tempo de resposta do Discord. Até o Discord responder ao último sinal do bot,
// a latência calculada pelo disgo é zero ou negativa.
func latencyText(client *bot.Client) string {
	if client.Gateway == nil {
		return "Sem ligação ao Discord"
	}
	latency := client.Gateway.Latency()
	if latency <= 0 {
		return "Ainda sem medição"
	}
	return fmt.Sprintf("%d ms", latency.Milliseconds())
}

// missingSettings diz que variáveis estão vazias e o que deixa de funcionar com cada uma. Nunca mostra os valores.
func missingSettings(cfg *config.Config) []string {
	settings := []struct{ name, value, effect string }{
		{"LINKS_CHANNEL_ID", cfg.LinksChannelID, "o `/links`, o `/publicar-links` e o `/editar-links` não funcionam"},
		{"FORBIDDEN_CHANNEL_ID", cfg.MuteChannelID, "ninguém é silenciado por escrever no canal proibido"},
		{"LOG_CHANNEL_ID", cfg.LogChannelID, "os castigos e o `/limpar` não são publicados no canal de registo"},
		{"TICKET_LOG_CHANNEL_ID", cfg.TicketLogChannelID, "os tickets são apagados sem guardar uma cópia"},
		{"ROLE_DEV", cfg.RoleDev, "este cargo não tem acesso aos comandos nem aos tickets"},
		{"ROLE_DIRECAO", cfg.RoleDirecao, "este cargo não tem acesso aos comandos nem aos tickets"},
		{"ROLE_NEEI", cfg.RoleNEEI, "os membros do NEEI também são silenciados no canal proibido"},
		{"ROLE_DEPAPE", cfg.RoleApoio, "este cargo não tem acesso aos comandos"},
		{"ROLE_PRESI_DEPTEC", cfg.RolePresiDeptec, "este cargo não tem acesso aos comandos"},
		{"ROLE_VICE_PRESI_DEPTEC", cfg.RoleVicePresiDeptec, "este cargo não tem acesso aos comandos"},
		{"ROLE_PRESI_APE", cfg.RolePresiApe, "este cargo não tem acesso aos comandos nem aos tickets, e não é avisado dos novos"},
		{"ROLE_VICE_PRESI_APE", cfg.RoleVicePresiApe, "este cargo não tem acesso aos tickets nem é avisado dos novos"},
	}

	var missing []string
	for _, s := range settings {
		if s.value == "" {
			missing = append(missing, fmt.Sprintf("- `%s`: %s", s.name, s.effect))
		}
	}
	return missing
}
