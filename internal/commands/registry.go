package commands

import (
	"NEEI-DiscordBot/internal/config"
	"slices"
	"strings"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/snowflake/v2"
	"github.com/rs/zerolog/log"
)

// BotCommand é a estrutura para os comandos dos bots
type BotCommand struct {
	Definition    discord.SlashCommandCreate // Extrai tudo do comando
	Handler       func(e *events.ApplicationCommandInteractionCreate)
	RequiredRoles []string
	Cooldown      time.Duration
	Ephemeral     bool

	// OpensModal é para comandos que respondem com um formulário. O Discord não deixa abrir um depois
	// de confirmar a interação, por isso o bot não a confirma e o handler tem 3 segundos para responder.
	OpensModal bool

	// Autocomplete sugere valores enquanto a pessoa escreve as opções. Pode ser nil.
	Autocomplete func(e *events.AutocompleteInteractionCreate)
}

// ComponentHandler trata um botão ou menu. O arg é o que vem depois de ":" no CustomID.
type ComponentHandler func(e *events.ComponentInteractionCreate, cfg *config.Config, arg string)

// ModalHandler trata um formulário submetido. O arg é o que vem depois de ":" no CustomID.
type ModalHandler func(e *events.ModalSubmitInteractionCreate, cfg *config.Config, arg string)

// CommandConfig é um type que precisa da config para retornar um comando
type CommandConfig func(cfg *config.Config) BotCommand

var (
	// CommandMap mapeia o nome do comando para o seu handler
	CommandMap = make(map[string]BotCommand)

	// ComandosApresentar é uma lista para mostrar os comandos disponíveis no discord
	ComandosApresentar []discord.SlashCommandCreate

	// ComandosLista é uma lista que contém todos os comandos para registar após o load da config
	ComandosLista []CommandConfig

	// componentHandlers e modalHandlers mapeiam o CustomID, sem o argumento, para o handler
	componentHandlers = make(map[string]ComponentHandler)
	modalHandlers     = make(map[string]ModalHandler)
)

// AddComponent regista o handler dos botões ou menus com o CustomID "id" ou "id:argumento"
func AddComponent(id string, handler ComponentHandler) {
	componentHandlers[id] = handler
}

// AddModal regista o handler dos formulários com o CustomID "id" ou "id:argumento"
func AddModal(id string, handler ModalHandler) {
	modalHandlers[id] = handler
}

// FindComponent devolve o handler e o argumento de um CustomID
func FindComponent(customID string) (handler ComponentHandler, arg string, ok bool) {
	id, arg, _ := strings.Cut(customID, ":")
	handler, ok = componentHandlers[id]
	return handler, arg, ok
}

// FindModal devolve o handler e o argumento de um CustomID
func FindModal(customID string) (handler ModalHandler, arg string, ok bool) {
	id, arg, _ := strings.Cut(customID, ":")
	handler, ok = modalHandlers[id]
	return handler, arg, ok
}

// HasRole indica se o membro tem um dos cargos
func HasRole(member *discord.ResolvedMember, roles []string) bool {
	return member != nil && slices.ContainsFunc(member.RoleIDs, func(id snowflake.ID) bool {
		return slices.Contains(roles, id.String())
	})
}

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

	// Todos os comandos precisam de um servidor, por isso não aparecem nas mensagens privadas
	cmd.Definition.Contexts = []discord.InteractionContextType{discord.InteractionContextTypeGuild}

	// Registamos o comando
	CommandMap[cmd.Definition.Name] = cmd
	ComandosApresentar = append(ComandosApresentar, cmd.Definition)

	// Log de sucesso
	cmdLogger.Debug().
		Str("description", cmd.Definition.Description).
		Int("options_count", len(cmd.Definition.Options)).
		Msg("Comando registado com sucesso.")
}
