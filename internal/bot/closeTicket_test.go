package bot

import (
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	"NEEI-DiscordBot/internal/config"
	"NEEI-DiscordBot/internal/discordtest"

	"github.com/disgoorg/disgo"
	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/rest"
)

const (
	ticketPath         = "/channels/" + channelID
	ticketMessagesPath = ticketPath + "/messages"
	ticketLogPath      = "/channels/23/messages"

	// A ordem é a do Discord, da mais recente para a mais antiga
	ticketConversation = `[
		{"id": "63", "type": 0, "timestamp": "2026-12-25T10:02:00Z", "author": {"id": "41", "username": "rui"}, "content": "", "attachments": [{"id": "70", "filename": "ecra.png", "url": "https://cdn.discordapp.com/ecra.png", "size": 4}]},
		{"id": "62", "type": 0, "timestamp": "2026-12-25T10:01:00Z", "author": {"id": "40", "username": "ana"}, "content": "Olá <@41>, não há ligação ção", "mentions": [{"id": "41", "username": "rui"}]},
		{"id": "61", "type": 0, "timestamp": "2026-12-25T10:00:00Z", "author": {"id": "2", "username": "neei", "bot": true}, "content": "", "embeds": [{"title": "Ticket", "description": "A descrição inicial"}]}
	]`
)

func ticketLogConfig() *config.Config {
	cfg := testConfig()
	cfg.TicketLogChannelID = "23"
	return cfg
}

// newTicketServer simula um servidor em que o canal da interação tem este nome e tópico
func newTicketServer(t *testing.T, name, topic string) *discordtest.Server {
	t.Helper()
	useCDN(t, func(*http.Request) (int, string) { return 200, "PNG!" })
	s := discordtest.New(t)
	s.Respond("GET", ticketPath, 200, fmt.Sprintf(`{"id": %q, "type": 0, "guild_id": %q, "name": %q, "topic": %s}`, channelID, serverID, name, topic))
	s.Respond("GET", ticketMessagesPath, 200, ticketConversation)
	return s
}

// useCDN responde aos pedidos de ficheiros no lugar do Discord
func useCDN(t *testing.T, respond func(*http.Request) (status int, content string)) {
	t.Helper()
	old := attachmentClient.Transport
	attachmentClient.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		status, content := respond(r)
		return &http.Response{
			StatusCode: status, Status: strconv.Itoa(status), Request: r,
			Header: http.Header{"Location": {"https://exemplo.pt/"}}, Body: io.NopCloser(strings.NewReader(content)),
		}, nil
	})
	t.Cleanup(func() { attachmentClient.Transport = old })
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func confirmClose(t *testing.T, s *discordtest.Server, cfg *config.Config) {
	t.Helper()
	buttonHandler(cfg)(s.Component(t, button("ticketCloseConfirm")))
}

func countRequests(s *discordtest.Server, method, path string) (n int) {
	for _, r := range s.Requests() {
		if r.Method == method && r.Path == path {
			n++
		}
	}
	return n
}

// expectNotDeleted verifica que o canal ficou intacto e que a pessoa sabe porquê
func expectNotDeleted(t *testing.T, s *discordtest.Server, reason string) {
	t.Helper()
	if countRequests(s, "DELETE", ticketPath) != 0 {
		t.Fatal("O canal não devia ter sido apagado.")
	}
	if res := body[message](t, s, "PATCH", originalPath).text(); !strings.Contains(res, reason) {
		t.Fatalf("Resposta incorreta. Esperava %q em: %q", reason, res)
	}
}

func TestTicketCloseAsksConfirmation(t *testing.T) {
	for _, tt := range []struct {
		name string
		cfg  *config.Config
		copy bool
	}{{"com cópia", ticketLogConfig(), true}, {"sem cópia", testConfig(), false}} {
		t.Run(tt.name, func(t *testing.T) {
			s := discordtest.New(t)
			buttonHandler(tt.cfg)(s.Component(t, button("ticketCloseButton")))

			if len(s.Requests()) != 1 {
				t.Fatalf("Só devia pedir confirmação: %+v", s.Requests())
			}
			res := body[response](t, s, "POST", callbackPath)
			if res.Type != 4 || res.Data.Flags != 64 || strings.Contains(res.Data.text(), "1000 mensagens mais recentes") != tt.copy {
				t.Fatalf("Confirmação incorreta: %+v", res)
			}
			buttons := res.Data.Components[0].Components
			if len(buttons) != 2 || buttons[0].CustomID != "ticketCloseConfirm" || buttons[0].Style != 4 || buttons[1].CustomID != "cancel" {
				t.Fatalf("Botões incorretos: %+v", buttons)
			}
		})
	}
}

func TestTicketCloseCancel(t *testing.T) {
	s := discordtest.New(t)
	buttonHandler(testConfig())(s.Component(t, button("cancel")))

	res := body[response](t, s, "POST", callbackPath)
	if len(s.Requests()) != 1 || res.Type != 7 || res.Data.text() != "Cancelado." || len(res.Data.Components) != 0 {
		t.Fatalf("Cancelar só devia substituir a mensagem: %+v", s.Requests())
	}
	if r, _ := s.Find("POST", callbackPath); !strings.Contains(r.Body, `"components":[]`) {
		t.Fatalf("Os botões deviam ser retirados: %s", r.Body)
	}
}

func TestTicketCloseWithoutLog(t *testing.T) {
	s := newTicketServer(t, "ticket-ana", `null`)
	confirmClose(t, s, testConfig())

	if first := s.Requests()[0]; first.Path != callbackPath || !strings.Contains(first.Body, `"type":7`) {
		t.Fatalf("A interação devia ser confirmada antes de tudo: %+v", first)
	}
	if countRequests(s, "DELETE", ticketPath) != 1 || countRequests(s, "GET", ticketMessagesPath) != 0 || len(s.Requests()) != 3 {
		t.Fatalf("Devia só ler e apagar o canal: %+v", s.Requests())
	}
}

// readLog devolve o JSON e o ficheiro da mensagem enviada para o canal da equipa
func readLog(t *testing.T, s *discordtest.Server) (payload, filename, file string) {
	t.Helper()
	r, ok := s.Find("POST", ticketLogPath)
	if !ok {
		t.Fatalf("A cópia não foi enviada: %+v", s.Requests())
	}
	_, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil {
		t.Fatal(err)
	}
	reader := multipart.NewReader(strings.NewReader(r.Body), params["boundary"])
	for {
		part, err := reader.NextPart()
		if err != nil {
			return payload, filename, file
		}
		content, _ := io.ReadAll(part)
		if part.FormName() == "payload_json" {
			payload = string(content)
		} else {
			filename, file = part.FileName(), string(content)
		}
	}
}

func TestTicketCloseTranscript(t *testing.T) {
	// O tópico foi escrito pelo bot, por isso o nome pode ter mudado
	s := newTicketServer(t, "resolvido", `"Ticket do utilizador 41"`)
	confirmClose(t, s, ticketLogConfig())

	payload, filename, file := readLog(t, s)
	payload = strings.NewReplacer(`\u003c`, "<", `\u003e`, ">").Replace(payload)
	for _, expected := range []string{"resolvido", "<@41>", "<@40> (ana)", `"value":"3"`, `"allowed_mentions":{"parse":[],"roles":[],"users":[]`} {
		if !strings.Contains(payload, expected) {
			t.Errorf("Falta %q no embed: %s", expected, payload)
		}
	}
	if filename != "ticket-20.txt" {
		t.Errorf("Nome do ficheiro incorreto: %q", filename)
	}
	const expected = `Conversa do canal resolvido (horas em UTC)

[2026-12-25 10:00:00] neei (2)
Ticket
A descrição inicial

[2026-12-25 10:01:00] ana (40)
Olá @rui, não há ligação ção

[2026-12-25 10:02:00] rui (41)
[ficheiro] 1-ecra.png: https://cdn.discordapp.com/ecra.png
`
	if file != expected {
		t.Errorf("Conversa incorreta. Esperado:\n%s\nEncontrado:\n%s", expected, file)
	}

	requests := s.Requests()
	if last := requests[len(requests)-1]; last.Method != "DELETE" || last.Path != ticketPath {
		t.Fatalf("O canal devia ser apagado depois da cópia: %+v", last)
	}
}

func TestTicketCloseUnknownOwner(t *testing.T) {
	s := newTicketServer(t, "ticket-ana", `"A tratar pelo Rui"`)
	confirmClose(t, s, ticketLogConfig())
	if payload, _, _ := readLog(t, s); !strings.Contains(payload, "Desconhecido") {
		t.Errorf("Sem o tópico do bot não se sabe quem abriu: %s", payload)
	}
	if countRequests(s, "DELETE", ticketPath) != 1 {
		t.Error("O ticket devia ter sido apagado.")
	}
}

func TestTicketCloseTranscriptFails(t *testing.T) {
	const forbidden = `{"code": 50013, "message": "Missing Permissions"}`
	const reason = "Não consegui guardar a cópia"

	t.Run("sem ler as mensagens", func(t *testing.T) {
		s := newTicketServer(t, "ticket-ana", `null`)
		s.Respond("GET", ticketMessagesPath, 403, forbidden)
		confirmClose(t, s, ticketLogConfig())
		expectNotDeleted(t, s, reason)
	})
	t.Run("sem publicar no canal da equipa", func(t *testing.T) {
		s := newTicketServer(t, "ticket-ana", `null`)
		s.Respond("POST", ticketLogPath, 403, forbidden)
		confirmClose(t, s, ticketLogConfig())
		expectNotDeleted(t, s, reason)
	})
	t.Run("canal da equipa inválido", func(t *testing.T) {
		s := newTicketServer(t, "ticket-ana", `null`)
		cfg := ticketLogConfig()
		cfg.TicketLogChannelID = "invalido"
		confirmClose(t, s, cfg)
		expectNotDeleted(t, s, reason)
	})
}

// TestTicketCloseHiddenContent verifica que uma cópia sem texto não conta como cópia
func TestTicketCloseHiddenContent(t *testing.T) {
	const hidden = `[{"id": "61", "type": 0, "timestamp": "2026-12-25T10:00:00Z", "author": {"id": "40", "username": "ana"}, "content": ""}]`

	t.Run("sem Message Content Intent", func(t *testing.T) {
		s := newTicketServer(t, "ticket-ana", `null`)
		s.Respond("GET", ticketMessagesPath, 200, hidden)
		s.Respond("GET", "/applications/@me", 200, `{"id": "2", "flags": 0}`)
		confirmClose(t, s, ticketLogConfig())
		expectNotDeleted(t, s, "Message Content Intent")
	})
	t.Run("com Message Content Intent", func(t *testing.T) {
		s := newTicketServer(t, "ticket-ana", `null`)
		s.Respond("GET", ticketMessagesPath, 200, hidden)
		s.Respond("GET", "/applications/@me", 200, `{"id": "2", "flags": 524288}`)
		confirmClose(t, s, ticketLogConfig())
		if _, _, file := readLog(t, s); !strings.Contains(file, "[mensagem sem texto]") {
			t.Errorf("Conversa incorreta: %s", file)
		}
		if countRequests(s, "DELETE", ticketPath) != 1 {
			t.Error("O ticket devia ter sido apagado.")
		}
	})
}

func TestTicketCloseRefused(t *testing.T) {
	t.Run("canal que não é um ticket", func(t *testing.T) {
		s := newTicketServer(t, "geral", `"Conversa geral"`)
		confirmClose(t, s, ticketLogConfig())
		expectNotDeleted(t, s, "não é um ticket")
		if countRequests(s, "POST", ticketLogPath) != 0 {
			t.Error("A conversa não devia ter sido copiada.")
		}
	})
	t.Run("erro ao ler o canal", func(t *testing.T) {
		s := newTicketServer(t, "ticket-ana", `null`)
		s.Respond("GET", ticketPath, 403, `{"code": 50001, "message": "Missing Access"}`)
		confirmClose(t, s, testConfig())
		expectNotDeleted(t, s, "não o apaguei")
	})
	t.Run("erro ao apagar", func(t *testing.T) {
		s := newTicketServer(t, "ticket-ana", `null`)
		s.Respond("DELETE", ticketPath, 403, `{"code": 50013, "message": "Missing Permissions"}`)
		confirmClose(t, s, testConfig())
		if res := body[message](t, s, "PATCH", originalPath).text(); !strings.Contains(res, "Não consegui apagar o canal") {
			t.Fatalf("Resposta incorreta: %q", res)
		}
	})
}

// TestTicketCloseConcurrent verifica que várias confirmações ao mesmo tempo só guardam uma cópia
func TestTicketCloseConcurrent(t *testing.T) {
	s := newTicketServer(t, "ticket-ana", `null`)
	s.After("DELETE", ticketPath, func() {
		s.Respond("GET", ticketPath, 404, `{"code": 10003, "message": "Unknown Channel"}`)
	})

	var group sync.WaitGroup
	for range 5 {
		e := s.Component(t, button("ticketCloseConfirm"))
		group.Go(func() { buttonHandler(ticketLogConfig())(e) })
	}
	group.Wait()

	if copies, deletes := countRequests(s, "POST", ticketLogPath), countRequests(s, "DELETE", ticketPath); copies != 2 || deletes != 1 {
		t.Fatalf("Esperada 1 cópia (conversa e ficheiro) e 1 canal apagado, Encontrado: %d e %d", copies, deletes)
	}
}

// TestTicketMessagesPages usa um canal que respeita os parâmetros before e limit, com IDs de 1 a total
func TestTicketMessagesPages(t *testing.T) {
	for _, tt := range []struct {
		total, first, count int
		cut                 bool
	}{
		{0, 0, 0, false},
		{100, 1, 100, false},
		{250, 1, 250, false},
		{1000, 1, 1000, false},
		{1001, 2, 1000, true},
		{1500, 501, 1000, true},
	} {
		t.Run(strconv.Itoa(tt.total), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
				next := tt.total
				if before, err := strconv.Atoi(r.URL.Query().Get("before")); err == nil {
					next = before - 1
				}
				page := []map[string]any{}
				for ; next > 0 && len(page) < limit; next-- {
					page = append(page, map[string]any{"id": strconv.Itoa(next), "content": "olá"})
				}
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(page)
			}))
			defer server.Close()
			client, err := disgo.New(testToken, bot.WithRestClientConfigOpts(rest.WithURL(server.URL), rest.WithHTTPClient(server.Client())))
			if err != nil {
				t.Fatal(err)
			}

			messages, cut, err := ticketMessages(client, 20)
			if err != nil || len(messages) != tt.count || cut != tt.cut {
				t.Fatalf("Esperadas %d mensagens (cortado: %t), Encontradas: %d (cortado: %t, erro: %v)", tt.count, tt.cut, len(messages), cut, err)
			}
			for i, m := range messages {
				if int(m.ID) != tt.first+i {
					t.Fatalf("Ordem incorreta na posição %d: %d", i, m.ID)
				}
			}
			if strings.Contains(transcript("x", messages, cut), "não foram guardadas") != tt.cut {
				t.Error("O ficheiro devia dizer se a conversa foi cortada.")
			}
		})
	}
}
