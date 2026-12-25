// Package discordtest simula o Discord, para testar comandos e eventos sem usar a rede
package discordtest

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/disgoorg/disgo"
	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/disgo/rest"
)

// token tem o formato de um token real, mas só contém o ID 100000000000000000
const token = "MTAwMDAwMDAwMDAwMDAwMDAw.teste.teste"

// Request é um pedido que o bot fez ao Discord
type Request struct {
	Method string
	Path   string // sem o prefixo da API, e.g. /channels/1/messages
	Query  url.Values
	Header http.Header
	Body   string
}

// Server é o Discord simulado. Responde "{}" a tudo o que não tiver resposta definida
type Server struct {
	Client *bot.Client

	mu        sync.Mutex
	requests  []Request
	responses map[string]response
	after     map[string]func()
}

type response struct {
	status int
	body   string
}

// New cria um Discord simulado e um cliente ligado a ele
func New(t *testing.T, opts ...bot.ConfigOpt) *Server {
	t.Helper()

	s := &Server{responses: map[string]response{}, after: map[string]func(){}}
	server := httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(server.Close)

	opts = append(opts, bot.WithRestClientConfigOpts(
		rest.WithURL(server.URL),
		rest.WithHTTPClient(server.Client()),
	))
	client, err := disgo.New(token, opts...)
	if err != nil {
		t.Fatalf("Falha ao criar o cliente de teste: %v", err)
	}
	s.Client = client
	return s
}

// Respond define a resposta a um pedido. O path não inclui a query
func (s *Server) Respond(method, path string, status int, body string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.responses[method+" "+path] = response{status, body}
}

// After corre uma função depois de receber um pedido e antes de lhe responder, para simular uma mudança no Discord
func (s *Server) After(method, path string, f func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.after[method+" "+path] = f
}

// Requests devolve os pedidos recebidos, por ordem
func (s *Server) Requests() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Request(nil), s.requests...)
}

// Find devolve o primeiro pedido com este método e path
func (s *Server) Find(method, path string) (Request, bool) {
	for _, r := range s.Requests() {
		if r.Method == method && r.Path == path {
			return r, true
		}
	}
	return Request{}, false
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)

	s.mu.Lock()
	s.requests = append(s.requests, Request{r.Method, r.URL.Path, r.URL.Query(), r.Header.Clone(), strings.TrimSpace(string(body))})
	res, ok := s.responses[r.Method+" "+r.URL.Path]
	after := s.after[r.Method+" "+r.URL.Path]
	s.mu.Unlock()
	if after != nil {
		after()
	}

	if !ok {
		res = response{http.StatusOK, "{}"}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(res.status)
	if res.status != http.StatusNoContent {
		_, _ = io.WriteString(w, res.body)
	}
}

// SlashCommand cria o evento de um comando a partir do JSON que o Discord envia
func (s *Server) SlashCommand(t *testing.T, payload string) *events.ApplicationCommandInteractionCreate {
	t.Helper()
	i := decode[discord.ApplicationCommandInteraction](t, payload)
	return &events.ApplicationCommandInteractionCreate{GenericEvent: s.event(), ApplicationCommandInteraction: i, Respond: s.respond(i)}
}

// Component cria o evento de um botão ou menu a partir do JSON que o Discord envia
func (s *Server) Component(t *testing.T, payload string) *events.ComponentInteractionCreate {
	t.Helper()
	i := decode[discord.ComponentInteraction](t, payload)
	return &events.ComponentInteractionCreate{GenericEvent: s.event(), ComponentInteraction: i, Respond: s.respond(i)}
}

// Modal cria o evento de um formulário submetido a partir do JSON que o Discord envia
func (s *Server) Modal(t *testing.T, payload string) *events.ModalSubmitInteractionCreate {
	t.Helper()
	i := decode[discord.ModalSubmitInteraction](t, payload)
	return &events.ModalSubmitInteractionCreate{GenericEvent: s.event(), ModalSubmitInteraction: i, Respond: s.respond(i)}
}

// GuildMessage cria o evento de uma mensagem num servidor a partir do JSON que o Discord envia
func (s *Server) GuildMessage(t *testing.T, payload string) *events.GuildMessageCreate {
	t.Helper()
	m := decode[discord.Message](t, payload)
	if m.GuildID == nil {
		t.Fatal("A mensagem de teste não tem guild_id.")
	}
	return &events.GuildMessageCreate{GenericGuildMessage: &events.GenericGuildMessage{
		GenericEvent: s.event(), MessageID: m.ID, Message: m, ChannelID: m.ChannelID, GuildID: *m.GuildID,
	}}
}

func (s *Server) event() *events.GenericEvent { return events.NewGenericEvent(s.Client, 0, 0) }

func (s *Server) respond(i discord.Interaction) events.InteractionResponderFunc {
	return func(responseType discord.InteractionResponseType, data discord.InteractionResponseData, opts ...rest.RequestOpt) error {
		return s.Client.Rest.CreateInteractionResponse(i.ID(), i.Token(), discord.InteractionResponse{Type: responseType, Data: data}, opts...)
	}
}

func decode[T any](t *testing.T, payload string) T {
	t.Helper()
	var v T
	if err := json.Unmarshal([]byte(payload), &v); err != nil {
		t.Fatalf("JSON de teste inválido: %v", err)
	}
	return v
}
