package bot

import (
	"NEEI-DiscordBot/internal/commands"
	"NEEI-DiscordBot/internal/config"
	"NEEI-DiscordBot/internal/queue"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/disgoorg/disgo"
	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/disgo/gateway"
	"github.com/disgoorg/disgo/rest"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

// Start função para iniciar o bot
func Start(ctx context.Context, token string, cfg *config.Config) (*bot.Client, error) {

	// Damos setup no logger e colocamos uma tag do componente
	logger := log.With().Str("component", "bot").Logger()
	logger.Info().Msg("A iniciar o bot...")

	// Iniciamos a queue com suporte a shutdown
	queue.StartQueue(ctx)

	// Iniciamos o cleaner de cooldowns
	startCooldownCleaner(ctx)

	// Preparamos o canal proibido
	forbidden := newForbiddenChannel(cfg)
	forbidden.startCleaner(ctx)
	forbidden.registerButtons()

	// Criamos o bot
	goBot, err := disgo.New(token,
		// Os logs do disgo passam a usar o nosso logger
		bot.WithLogger(slog.New(zerolog.NewSlogHandler(logger))),
		bot.WithRestClientConfigOpts(rest.WithHTTPClient(&http.Client{
			Timeout:   20 * time.Second,
			Transport: retryTransport{http.DefaultTransport},
		})),
		bot.WithGatewayConfigOpts(gateway.WithIntents(gateway.IntentsNonPrivileged)),
		// Cada evento corre na sua goroutine, para um pedido lento não atrasar os outros
		bot.WithEventManagerConfigOpts(bot.WithAsyncEventsEnabled()),
		// Se o disgo desistir de voltar a ligar, saímos com erro para o Docker reiniciar o bot
		bot.WithGatewayCloseHandler(func(_ gateway.Gateway, err error) {
			logger.Fatal().Err(err).Msg("Ligação ao Discord perdida.")
		}),
		// Registamos os handlers de eventos antes de iniciar o bot
		// O Ready pode chegar depois de o OpenGateway terminar, por isso só o evento tem sempre os dados do bot
		bot.WithEventListenerFunc(func(e *events.Ready) {
			logger.Info().
				Str("nome", e.User.Username).
				Str("id", e.User.ID.String()).
				Msg("Bot iniciado com sucesso!")
		}),
		bot.WithEventListenerFunc(slashCommandHandler),
		bot.WithEventListenerFunc(autocompleteHandler),
		bot.WithEventListenerFunc(buttonHandler(cfg)),
		bot.WithEventListenerFunc(modalHandler(cfg)),
		bot.WithEventListenerFunc(forbidden.onMessage),
	)
	if err != nil {
		logger.Error().Err(err).Msg("Falha ao criar sessão do bot.")
		return nil, fmt.Errorf("erro ao criar sessão do bot: %w", err)
	}

	// Se o erro for nulo, o bot foi iniciado com sucesso
	err = goBot.OpenGateway(ctx)
	if err != nil {
		logger.Error().Err(err).Msg("Falha ao iniciar websocket do bot.")
		return nil, fmt.Errorf("erro ao iniciar o bot: %w", err)
	}

	// Enviamos a lista toda num só pedido. Um pedido por comando chegava ao limite do Discord e parava 20 segundos.
	// O Discord remove os comandos que não estiverem na lista.
	definitions := make([]discord.ApplicationCommandCreate, len(commands.ComandosApresentar))
	for i, comm := range commands.ComandosApresentar {
		definitions[i] = comm
	}
	registered, err := goBot.Rest.SetGlobalCommands(goBot.ApplicationID, definitions)
	if err != nil {
		logger.Error().Err(err).Msg("Falha ao carregar comandos.")
		return nil, fmt.Errorf("erro ao carregar comandos: %w", err)
	}
	logger.Info().Int("count", len(registered)).Msg("Comandos carregados com sucesso!")

	forbidden.ensureWarning(goBot)

	return goBot, nil
}
