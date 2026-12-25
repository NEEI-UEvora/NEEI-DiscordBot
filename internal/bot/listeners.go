package bot

import (
	"NEEI-DiscordBot/internal/commands"
	"NEEI-DiscordBot/internal/config"
	"NEEI-DiscordBot/internal/pending"
	"NEEI-DiscordBot/internal/recent"
	"context"
	"slices"
	"sync"
	"time"

	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"
	"github.com/rs/zerolog/log"
)

const (
	// recentWindow é até quando apagamos as mensagens anteriores de quem escreve no canal proibido
	recentWindow = 10 * time.Minute
	// recentLimit é o máximo de mensagens lembradas por pessoa, igual ao que o Discord apaga num só pedido
	recentLimit = 100

	// incidentWindow é o tempo em que várias mensagens da mesma pessoa no canal proibido dão um só alerta
	incidentWindow = time.Minute
	// clockMargin cobre a diferença entre o nosso relógio e o do Discord
	clockMargin = 5 * time.Second
	// claimWindow é o tempo em que nos lembramos de que um alerta já foi tratado
	claimWindow = 24 * time.Hour

	// maxKnownChannels limita os canais lembrados. É mais do que o servidor deve ter, incluindo threads.
	maxKnownChannels = 1000

	forbiddenReason = "Mensagem no canal proibido"
)

// forbiddenChannel é o canal onde ninguém deve escrever, que serve para apanhar contas roubadas.
// Guarda tudo em memória, por isso esquece as mensagens e os alertas quando o bot reinicia.
type forbiddenChannel struct {
	cfg      *config.Config
	messages *recent.Messages[snowflake.ID]

	mutex     sync.Mutex
	incidents map[snowflake.ID]*incident // Por pessoa
	claims    map[snowflake.ID]time.Time // Alertas já tratados ou a ser tratados, por mensagem
	channels  map[snowflake.ID]bool      // Canais conhecidos, e se são threads do canal proibido

	bans *pending.Requests[snowflake.ID, alert] // Bans por confirmar, pelo ID do clique em Banir
}

// incident é uma ida ao canal proibido, que pode ter várias mensagens
type incident struct {
	start time.Time

	// O mutex faz as mensagens seguintes esperar que a primeira seja tratada
	mutex   sync.Mutex
	mutedAt time.Time // Zero se não foi possível silenciar
}

func newForbiddenChannel(cfg *config.Config) *forbiddenChannel {
	return &forbiddenChannel{
		cfg:       cfg,
		messages:  recent.New[snowflake.ID](recentWindow, recentLimit),
		incidents: make(map[snowflake.ID]*incident),
		claims:    make(map[snowflake.ID]time.Time),
		channels:  make(map[snowflake.ID]bool),
		bans:      pending.New[snowflake.ID, alert](banConfirmWindow),
	}
}

// startCleaner inicia uma goroutine que periodicamente esquece o que já não interessa
func (f *forbiddenChannel) startCleaner(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(1 * time.Minute)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				f.clean(time.Now())
			}
		}
	}()
}

func (f *forbiddenChannel) clean(now time.Time) {
	f.messages.Clean(now)

	f.mutex.Lock()
	defer f.mutex.Unlock()
	for id, inc := range f.incidents {
		if now.Sub(inc.start) > incidentWindow {
			delete(f.incidents, id)
		}
	}
	for id, at := range f.claims {
		if now.Sub(at) > claimWindow {
			delete(f.claims, id)
		}
	}
}

// onMessage só recebe mensagens de servidores, os DMs têm outro evento
func (f *forbiddenChannel) onMessage(e *events.GuildMessageCreate) {
	author := e.Message.Author

	// Ignora mensagens de bots, mensagens sem membro (como as dos webhooks) e avisos do Discord (e.g. entradas)
	if f.cfg.MuteChannelID == "" || author.Bot || e.Message.Member == nil || e.Message.Type.System() {
		return
	}
	// Uma mensagem que não se pode apagar fazia o Discord recusar apagar as outras com ela
	if !e.Message.Type.Deleteable() || f.exempt(*e.Message.Member) {
		return
	}

	now := time.Now()

	// Tem de ser lembrada antes de procurarmos o incidente, senão podia escapar entre os dois
	f.messages.Add(author.ID, e.ChannelID, e.MessageID, now)
	forbidden := f.isForbidden(e.Client(), e.ChannelID)
	inc, first := f.incident(author.ID, forbidden, now)
	switch {
	case first:
		f.punish(e, inc)
	case inc != nil:
		f.followUp(e, inc, forbidden)
	}
}

// isForbidden indica se o canal é o proibido ou uma thread dele. Só pergunta ao Discord uma vez por canal,
// porque o bot não usa a cache do disgo e uma thread nunca muda de canal.
func (f *forbiddenChannel) isForbidden(client *bot.Client, channelID snowflake.ID) bool {
	if channelID.String() == f.cfg.MuteChannelID {
		return true
	}
	f.mutex.Lock()
	forbidden, known := f.channels[channelID]
	f.mutex.Unlock()
	if known {
		return forbidden
	}

	channel, err := client.Rest.GetChannel(channelID)
	if err != nil {
		log.Warn().Err(err).Str("component", "forbiddenChannel").Str("channel", channelID.String()).Msg("Não foi possível saber se o canal é uma thread do canal proibido.")
		return false
	}
	if thread, ok := channel.(discord.GuildThread); ok {
		forbidden = thread.ParentID().String() == f.cfg.MuteChannelID
	}

	f.mutex.Lock()
	defer f.mutex.Unlock()
	if len(f.channels) >= maxKnownChannels {
		clear(f.channels)
	}
	f.channels[channelID] = forbidden
	return forbidden
}

// exempt indica se o membro pode escrever no canal: quem é do NEEI ou pode usar o /timeout
func (f *forbiddenChannel) exempt(member discord.Member) bool {
	roles := slices.Concat([]string{f.cfg.RoleNEEI}, commands.CommandMap["timeout"].RequiredRoles)
	return commands.HasRole(&discord.ResolvedMember{Member: member}, roles)
}

// incident devolve o incidente a decorrer da pessoa, ou nil. Com create, abre um se não houver,
// já trancado para as outras mensagens esperarem.
func (f *forbiddenChannel) incident(userID snowflake.ID, create bool, now time.Time) (inc *incident, first bool) {
	f.mutex.Lock()
	defer f.mutex.Unlock()

	if inc, ok := f.incidents[userID]; ok && now.Sub(inc.start) <= incidentWindow {
		return inc, false
	}
	if !create {
		return nil, false
	}
	inc = &incident{start: now}
	inc.mutex.Lock()
	f.incidents[userID] = inc
	return inc, true
}

// forget faz com que a próxima mensagem da pessoa no canal proibido volte a dar um alerta
func (f *forbiddenChannel) forget(userID snowflake.ID) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	delete(f.incidents, userID)
}

// punish trata a primeira mensagem: silencia a pessoa, apaga o que escreveu e avisa a equipa
func (f *forbiddenChannel) punish(e *events.GuildMessageCreate, inc *incident) {
	client := e.Client()
	author := e.Message.Author

	// Primeiro o silêncio, para a pessoa não escrever mais enquanto apagamos
	mute := f.mute(e, inc)

	// Sem a permissão especial, o Discord não envia o texto no evento. Temos de o pedir antes de apagar.
	var evidence discord.Message
	if message, err := client.Rest.GetMessage(e.ChannelID, e.MessageID); err != nil {
		log.Warn().Err(err).Str("component", "forbiddenChannel").Str("id", author.ID.String()).Msg("Não foi possível ler a mensagem do canal proibido.")
	} else {
		evidence = *message
	}

	deleted := f.sweep(client, author.ID)
	inc.mutex.Unlock()

	if _, err := commands.SendLog(client, f.cfg.LogChannelID, buildAlert(author, mute, deleted, evidence)); err != nil {
		// A próxima mensagem volta a tentar avisar a equipa
		f.forget(author.ID)
	}
	if mute.err == nil {
		f.notify(e, mute.until)
	}
}

// followUp trata uma mensagem de quem já foi apanhado há menos de um minuto, sem voltar a alertar a equipa
func (f *forbiddenChannel) followUp(e *events.GuildMessageCreate, inc *incident, forbidden bool) {
	inc.mutex.Lock()
	defer inc.mutex.Unlock()

	// As mensagens enviadas antes do silêncio podem chegar-nos depois de apagarmos as outras
	beforeMute := e.MessageID.Time().Before(inc.mutedAt.Add(clockMargin))
	if !beforeMute && !forbidden {
		return
	}

	// Ou o silêncio falhou, ou alguém o retirou entretanto
	if !beforeMute {
		if mute := f.mute(e, inc); mute.err == nil {
			f.notify(e, mute.until)
		}
	}
	f.sweep(e.Client(), e.Message.Author.ID)
}

func (f *forbiddenChannel) muteCase(e *events.GuildMessageCreate) commands.Case {
	return commands.Case{
		GuildID:   e.GuildID,
		Target:    e.Message.Author,
		Moderator: discord.User{ID: e.Client().ApplicationID, Username: "bot"},
		Reason:    forbiddenReason,
		Duration:  time.Duration(f.cfg.AutoMuteDuration) * time.Minute,
	}
}

// muteResult é como ficou o silêncio do membro
type muteResult struct {
	until   time.Time
	already bool // Já tinha um silêncio mais longo, que não é nosso
	err     error
}

// mute silencia o autor da mensagem, sem encurtar um silêncio mais longo. O inc tem de estar trancado.
func (f *forbiddenChannel) mute(e *events.GuildMessageCreate, inc *incident) muteResult {
	logger := log.With().Str("component", "forbiddenChannel").Str("user", e.Message.Author.Username).Str("id", e.Message.Author.ID.String()).Logger()

	c := f.muteCase(e)
	member, err := e.Client().Rest.GetMember(c.GuildID, c.Target.ID)
	if err != nil {
		logger.Warn().Err(err).Msg("Não foi possível saber se o membro já estava silenciado.")
	} else if current := member.CommunicationDisabledUntil; current != nil && current.After(time.Now().Add(c.Duration)) {
		inc.mutedAt = time.Now()
		logger.Info().Msg("Quem escreveu no canal proibido já tinha um silêncio mais longo.")
		return muteResult{until: *current, already: true}
	}

	until, err := c.Mute(e.Client())
	if err != nil {
		logger.Error().Err(err).Msg("Erro ao silenciar quem escreveu no canal proibido.")
		return muteResult{until: until, err: err}
	}
	inc.mutedAt = time.Now()
	logger.Info().Msgf("Utilizador silenciado durante %d minutos por enviar mensagem no canal proibido.", f.cfg.AutoMuteDuration)
	return muteResult{until: until}
}

func (f *forbiddenChannel) notify(e *events.GuildMessageCreate, until time.Time) {
	f.muteCase(e).NotifyTimeout(e.Client(), until, "Escreveste no canal <#"+f.cfg.MuteChannelID+">, onde ninguém deve escrever. "+
		"Esse canal serve para apanhar contas roubadas, por isso as tuas mensagens recentes foram apagadas.\n"+
		"**Se não foste tu, a tua conta pode ter sido roubada: muda já a palavra-passe do Discord e ativa a autenticação de dois fatores.** "+
		"Se foi engano, fala com alguém do NEEI.")
}

// sweepResult conta o que foi mesmo apagado
type sweepResult struct {
	messages, channels int
	failedChannels     int
}

// sweep apaga as mensagens recentes da pessoa em todos os canais
func (f *forbiddenChannel) sweep(client *bot.Client, userID snowflake.ID) sweepResult {
	var result sweepResult
	for channelID, ids := range f.messages.Take(userID, time.Now()) {
		var err error
		if len(ids) == 1 {
			err = client.Rest.DeleteMessage(channelID, ids[0])
		} else {
			err = client.Rest.BulkDeleteMessages(channelID, ids)
		}

		switch {
		case err == nil:
			result.messages += len(ids)
			result.channels++
		case rest.IsJSONErrorCode(err, rest.JSONErrorCodeUnknownMessage):
			// Alguém a apagou antes de nós
		default:
			result.failedChannels++
			log.Error().Err(err).Str("component", "forbiddenChannel").Str("id", userID.String()).Str("channel", channelID.String()).Msg("Erro ao apagar mensagens.")
		}
	}
	log.Info().Str("id", userID.String()).Int("messages", result.messages).Int("channels", result.channels).Msg("Mensagens de quem escreveu no canal proibido apagadas.")
	return result
}
