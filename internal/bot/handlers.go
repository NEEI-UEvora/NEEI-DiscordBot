package bot

import (
	"NEEI-DiscordBot/internal/commands"
	"NEEI-DiscordBot/internal/config"
	"NEEI-DiscordBot/internal/queue"
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/omit"
	"github.com/disgoorg/snowflake/v2"
	"github.com/rs/zerolog/log"
)

// maxCooldownDuration é o maior cooldown que qualquer comando pode ter.
// Usado para limpar entradas expiradas do mapa de cooldowns.
const maxCooldownDuration = 10 * time.Minute

// Variáveis globais para dar track no cooldown
var (
	// Formato mapa: UserID: NomeComando -> Ultima execução do comando
	userCooldowns = make(map[string]time.Time)
	cooldownMutex sync.Mutex
)

func slashCommandHandler(e *events.ApplicationCommandInteractionCreate) {
	// Puxamos as infos do comando, ignorando os dos menus de contexto
	cmdData, ok := e.Data.(discord.SlashCommandInteractionData)
	if !ok {
		log.Warn().Str("command", e.Data.CommandName()).Msg("Interação recebida de tipo desconhecido. Ignorada.")
		return
	}

	// Proteção contra DMs onde o Member é nulo
	if e.Member() == nil {
		log.Warn().Str("command", cmdData.CommandName()).Msg("Interação recebida sem Member (possível DM). Ignorada.")
		return
	}

	// Setup do logger e print do comando recebido
	logger := log.With().
		Str("component", "interactionHandler").
		Str("command", cmdData.CommandName()).
		Str("user", e.User().Username).
		Str("id", e.User().ID.String()).
		Str("guild", e.GuildID().String()).
		Logger()

	logger.Debug().Msg("Comando recebido!")

	// Verificamos se o comando existe
	if cmd, ok := commands.CommandMap[cmdData.CommandName()]; ok {

		if cmd.Cooldown > 0 {
			// Criamos uma key
			key := fmt.Sprintf("%s:%s", e.User().ID, cmdData.CommandName())

			cooldownMutex.Lock() // Damos lock para evitar conflitos
			lastExecution, found := userCooldowns[key]

			if found {
				elapsed := time.Since(lastExecution)
				if elapsed < cmd.Cooldown {
					remaining := cmd.Cooldown - elapsed
					cooldownMutex.Unlock() // Antes de retornar temos de dar unlock

					logger.Warn().
						Str("retry_after", remaining.String()).
						Msg("Comando em cooldown.")

					// Respondemos com um ephemeral para avisar o user
					commands.SendEphemeral(e, fmt.Sprintf("Comando em cooldown. Tente novamente em %.1f segundos.", remaining.Seconds()))
					return
				}
			}
			// Finalmente atualizamos o mapa
			userCooldowns[key] = time.Now()
			cooldownMutex.Unlock()
		}

		// Verificamos se o comando quer uma role
		if len(cmd.RequiredRoles) > 0 {
			authorized := false

			// Se no futuro houver atraso na verificação podemos usar um map
			// Double loop para verificar todas as roles
		RoleCheckLoop:
			for _, userRole := range e.Member().RoleIDs {
				for _, requiredRole := range cmd.RequiredRoles {
					if userRole.String() == requiredRole {
						authorized = true
						break RoleCheckLoop
					}
				}
			}

			if !authorized {
				logger.Warn().
					Any("user_roles", e.Member().RoleIDs).
					Strs("required_roles", cmd.RequiredRoles).
					Msg("Tentativa de comando não autorizado.")

				commands.SendEphemeral(e, "Acesso restrito aos cargos autorizados.")
				return
			}
			logger.Debug().Msg("Comando autorizado.")
		}

		// Verificamos se o handler existe
		if cmd.Handler == nil {
			logger.Error().Msg("Comando existe no mapa mas Handler é nulo.")
			commands.SendEphemeral(e, "Erro interno do bot.")
			return
		}

		logger.Info().Msg("Comando handler a ser executado.")

		// ACK imediato para o token não expirar enquanto o comando é processado
		if err := commands.DeferResponse(e, cmd.Ephemeral); err != nil {
			logger.Error().Err(err).Msg("Falha ao defer a resposta da interação.")
			return
		}

		// Damos enqueue no comando
		queue.Enqueue(e, cmd.Handler)
	} else {
		// Caso do comando não existir
		logger.Warn().Msg("Interação recebida para comando desconhecido.")
		commands.SendEphemeral(e, "Comando desconhecido.")

	}
}

func buttonHandler(cfg *config.Config) func(e *events.ComponentInteractionCreate) {
	return func(e *events.ComponentInteractionCreate) {
		handleButtonInteraction(e, cfg)
	}
}

func handleButtonInteraction(e *events.ComponentInteractionCreate, cfg *config.Config) {
	customID := e.Data.CustomID()

	switch customID {
	case "ticketCreateButton":
		input := discord.TextInputComponent{
			CustomID:    "ticketReason",
			Style:       discord.TextInputStyleParagraph,
			Placeholder: "Ex. Não consigo falar no canal de voz, ou tenho uma sugestão para o servidor.",
			Required:    true,
			MinLength:   omit.Ptr(10),
			MaxLength:   2000,
		}
		err := e.Modal(discord.ModalCreate{
			CustomID: "ticketCreationModal",
			Title:    "Criar Ticket",
			Components: []discord.LayoutComponent{
				discord.NewLabel("Descreva o seu problema:", input),
			},
		})
		if err != nil {
			log.Error().Err(err).Msg("Erro ao abrir modal de criação de ticket.")
		}
	case "ticketCloseButton":
		err := e.Client().Rest.DeleteChannel(e.Channel().ID())
		if err != nil {
			log.Error().Err(err).Msg("Erro ao fechar ticket.")
			commands.SendEphemeral(e, "Erro interno do bot.")
			return
		}

		log.Info().Str("channel_id", e.Channel().ID().String()).Msg("Ticket fechado.")
	default:
		// Verifica se é um botão de navegação do comando links
		if strings.HasPrefix(customID, "links_prev_") || strings.HasPrefix(customID, "links_next_") {
			handleLinksNavigation(e, cfg)
			return
		}
		log.Warn().Str("custom_id", customID).Msg("Interação de botão recebida com CustomID desconhecido. Ignorada.")
		commands.SendEphemeral(e, "Ação desconhecida.")
	}
}

func modalHandler(cfg *config.Config) func(e *events.ModalSubmitInteractionCreate) {
	return func(e *events.ModalSubmitInteractionCreate) {
		handleModalSubmit(e, cfg)
	}
}

func handleModalSubmit(e *events.ModalSubmitInteractionCreate, cfg *config.Config) {
	data := e.Data

	switch data.CustomID {
	case "ticketCreationModal":
		if err := commands.DeferResponse(e, true); err != nil {
			return
		}

		description := data.Text("ticketReason")

		channel, err := e.Client().Rest.GetChannel(e.Channel().ID())
		if err != nil {
			log.Error().Err(err).Msg("Erro ao obter canal para ticket.")
			commands.EditDeferredResponse(e, "Erro interno do bot.")
			return
		}

		// O ticket fica na categoria do canal onde está o botão
		var categoryID *snowflake.ID
		if guildChannel, ok := channel.(discord.GuildChannel); ok {
			categoryID = guildChannel.ParentID()
		}

		createTicket(e, description, categoryID, cfg)

	default:
		log.Warn().Str("custom_id", data.CustomID).Msg("Interação de modal recebida com CustomID desconhecido. Ignorada.")
		commands.SendEphemeral(e, "Ação desconhecida.")
	}
}

// startCooldownCleaner inicia uma goroutine que periodicamente limpa entradas expiradas do mapa de cooldowns
func startCooldownCleaner(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(1 * time.Minute)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				now := time.Now()
				cooldownMutex.Lock()
				for key, lastExec := range userCooldowns {
					if now.Sub(lastExec) > maxCooldownDuration {
						delete(userCooldowns, key)
					}
				}
				cooldownMutex.Unlock()
			}
		}
	}()
}

func handleLinksNavigation(e *events.ComponentInteractionCreate, cfg *config.Config) {
	logger := log.With().Str("component", "linksNavigation").Str("user", e.User().Username).Logger()

	customID := e.Data.CustomID()

	// Extrai o índice atual do CustomID (ex: "links_next_0" -> 0)
	var currentIndex int
	var err error
	if strings.HasPrefix(customID, "links_next_") {
		_, err = fmt.Sscanf(customID, "links_next_%d", &currentIndex)
		currentIndex++
	} else {
		_, err = fmt.Sscanf(customID, "links_prev_%d", &currentIndex)
		currentIndex--
	}
	if err != nil {
		logger.Error().Err(err).Str("customID", customID).Msg("CustomID de navegação inválido.")
		commands.SendEphemeral(e, "❌ Erro ao navegar nos links.")
		return
	}

	// Lê as mensagens do canal de links
	messages, err := commands.ReadLinksChannel(e.Client(), cfg)
	if err != nil {
		logger.Error().Err(err).Msg("Erro ao ler o canal de links na navegação.")
		commands.SendEphemeral(e, "❌ Erro ao ler o canal de links.")
		return
	}

	sections := commands.ParseLinksFromMessages(messages)
	orderedKeys := commands.GetOrderedSectionKeys(sections)

	// O canal pode ter mudado desde que a mensagem com os botões foi enviada
	if len(orderedKeys) == 0 {
		logger.Warn().Msg("Nenhuma secção encontrada no canal de links.")
		commands.SendEphemeral(e, "❌ Nenhuma secção encontrada. Verifica o canal de links.")
		return
	}

	// Garante que o índice está dentro dos limites
	if currentIndex < 0 {
		currentIndex = 0
	}
	if currentIndex >= len(orderedKeys) {
		currentIndex = len(orderedKeys) - 1
	}

	embed := commands.BuildLinksEmbed(sections, orderedKeys, currentIndex)
	components := commands.BuildLinksComponents(orderedKeys, currentIndex)

	// Atualiza a mensagem existente
	err = e.UpdateMessage(discord.MessageUpdate{
		Embeds:     &[]discord.Embed{embed},
		Components: &components,
	})
	if err != nil {
		logger.Error().Err(err).Msg("Erro ao atualizar embed de links.")
		return
	}

	logger.Info().Int("index", currentIndex).Msg("Navegação de links executada com sucesso.")
}
