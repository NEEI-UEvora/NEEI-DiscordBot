package commands

import (
	"NEEI-DiscordBot/internal/config"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/rs/zerolog/log"
)

// BotCommand é a estrutura para os comandos dos bots
type BotCommand struct {
	Definition    discord.SlashCommandCreate // Extrai tudo do comando
	Handler       func(e *events.ApplicationCommandInteractionCreate)
	RequiredRoles []string
	Cooldown      time.Duration
	Ephemeral     bool
}

// CommandConfig é um type que precisa da config para retornar um comando
type CommandConfig func(cfg *config.Config) BotCommand

var (
	// CommandMap mapeia o nome do comando para o seu handler
	CommandMap = make(map[string]BotCommand)

	// ComandosApresentar é uma lista para mostrar os comandos disponíveis no discord
	ComandosApresentar []discord.SlashCommandCreate

	// ComandosLista é uma lista que contém todos os comandos para registar após o load da config
	ComandosLista []CommandConfig
)

// AddCommand adiciona um novo comando à lista de comandos para registar
func AddCommand(cmd CommandConfig) {
	ComandosLista = append(ComandosLista, cmd)
}

func InitCommands(cfg *config.Config) {

	logger := log.With().Str("component", "initCommands").Logger()

	logger.Debug().Int("count", len(ComandosLista)).Msg("Registando comandos.")

	// Iteramos sobre a lista de comandos
	for _, cmd := range ComandosLista {
		// Registamos o comando
		RegisterCommand(cmd(cfg))
	}
}

// RegisterCommand regista um novo comando no bot
func RegisterCommand(cmd BotCommand) {

	// Criamos um logger para o comando
	logger := log.With().Str("component", "registerCommand").Logger()

	// Verificamos se o comando tem dados
	if cmd.Definition.Name == "" {
		logger.Error().Msg("Comando sem dados tentou ser registado.")
		return
	}

	// Agora podemos ter um logger com o nome do comando
	cmdLogger := logger.With().Str("command", cmd.Definition.Name).Logger()

	// Verificamos duplicidade de comando, edge case
	if _, exists := CommandMap[cmd.Definition.Name]; exists {
		cmdLogger.Warn().Msg("Tentativa de registar comando duplicado.")
	}

	// Registamos o comando
	CommandMap[cmd.Definition.Name] = cmd
	ComandosApresentar = append(ComandosApresentar, cmd.Definition)

	// Log de sucesso
	cmdLogger.Debug().
		Str("description", cmd.Definition.Description).
		Int("options_count", len(cmd.Definition.Options)).
		Msg("Comando registado com sucesso.")
}
