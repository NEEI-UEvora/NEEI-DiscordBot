package bot

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"NEEI-DiscordBot/internal/commands"

	"github.com/disgoorg/disgo/discord"
	"github.com/gorilla/websocket"
	"github.com/klauspost/compress/zstd"
)

// testToken tem o formato de um token real, mas só contém o ID 100000000000000000
const testToken = "MTAwMDAwMDAwMDAwMDAwMDAw.teste.teste"

// fakeDiscord simula a API e o gateway do Discord, com a compressão que o disgo usa por omissão
type fakeDiscord struct {
	t   *testing.T
	url string

	// closeCode, se definido, é o código com que o gateway fecha a ligação depois do READY
	closeCode int

	mu       sync.Mutex
	requests []string
	commands string // Lista de comandos que o bot enviou
}

func (f *fakeDiscord) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if websocket.IsWebSocketUpgrade(r) {
		f.serveGateway(w, r)
		return
	}

	path := r.URL.Path[strings.Index(r.URL.Path, "/v10")+len("/v10"):]
	f.mu.Lock()
	f.requests = append(f.requests, r.Method+" "+path)
	f.mu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	switch {
	case path == "/gateway":
		_, _ = io.WriteString(w, `{"url": "`+strings.Replace(f.url, "http", "ws", 1)+`"}`)
	case r.Method == http.MethodGet:
		_, _ = io.WriteString(w, `[]`)
	case r.Method == http.MethodPut:
		body, _ := io.ReadAll(r.Body)
		f.mu.Lock()
		f.commands = string(body)
		f.mu.Unlock()
		_, _ = io.WriteString(w, `[{"id": "1", "type": 1, "application_id": "100000000000000000", "name": "teste", "description": "Atual", "version": "1"}]`)
	default:
		_, _ = io.WriteString(w, `{"id": "1", "type": 1, "application_id": "100000000000000000", "name": "teste", "description": "Atual", "version": "1"}`)
	}
}

// serveGateway envia HELLO, espera pelo IDENTIFY e envia READY
func (f *fakeDiscord) serveGateway(w http.ResponseWriter, r *http.Request) {
	upgrader := websocket.Upgrader{}
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		f.t.Errorf("Falha ao abrir o websocket: %v", err)
		return
	}
	defer func() { _ = conn.Close() }()

	// A compressão é contínua, por isso o encoder dura toda a ligação
	var buf strings.Builder
	encoder, err := zstd.NewWriter(&buf)
	if err != nil {
		f.t.Errorf("Falha ao criar o encoder: %v", err)
		return
	}
	send := func(payload string) {
		buf.Reset()
		_, _ = encoder.Write([]byte(payload))
		_ = encoder.Flush()
		_ = conn.WriteMessage(websocket.BinaryMessage, []byte(buf.String()))
	}

	send(`{"op": 10, "d": {"heartbeat_interval": 45000}}`)
	if _, identify, err := conn.ReadMessage(); err != nil || !strings.Contains(string(identify), `"op":2`) {
		f.t.Errorf("Esperava o IDENTIFY, Encontrado: %s (erro: %v)", identify, err)
		return
	}
	send(`{"op": 0, "s": 1, "t": "READY", "d": {
		"v": 10, "session_id": "sessao", "resume_gateway_url": "` + strings.Replace(f.url, "http", "ws", 1) + `", "guilds": [],
		"user": {"id": "100000000000000000", "username": "neei", "discriminator": "0", "bot": true},
		"application": {"id": "100000000000000000", "flags": 0}
	}}`)

	if f.closeCode != 0 {
		_ = conn.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(f.closeCode, ""))
	}

	// Mantém a ligação aberta até o bot a fechar
	for {
		if _, _, err := conn.ReadMessage(); err != nil {
			return
		}
	}
}

// redirect envia para o Discord simulado tudo o que ia para o verdadeiro
type redirect struct {
	target *url.URL
	next   http.RoundTripper
}

func (r redirect) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.URL.Scheme, req.URL.Host, req.Host = r.target.Scheme, r.target.Host, r.target.Host
	return r.next.RoundTrip(req)
}

func newFakeDiscord(t *testing.T) *fakeDiscord {
	t.Helper()
	f := &fakeDiscord{t: t}
	server := httptest.NewServer(f)
	f.url = server.URL
	target, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("URL de teste inválido: %v", err)
	}

	// O cliente HTTP do disgo usa o transporte por omissão, que é a única forma de desviar o Start
	old := http.DefaultTransport
	http.DefaultTransport = redirect{target, server.Client().Transport}
	t.Cleanup(func() {
		http.DefaultTransport = old
		server.Close()
	})
	return f
}

func TestStart(t *testing.T) {
	f := newFakeDiscord(t)

	oldMap, oldList := commands.CommandMap, commands.ComandosApresentar
	commands.CommandMap = map[string]commands.BotCommand{"teste": {}}
	commands.ComandosApresentar = []discord.SlashCommandCreate{{Name: "teste", Description: "Atual"}, {Name: "outro", Description: "Atual"}}
	t.Cleanup(func() { commands.CommandMap, commands.ComandosApresentar = oldMap, oldList })

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	client, err := Start(ctx, testToken, testConfig())
	if err != nil {
		t.Fatalf("O bot devia ter iniciado: %v", err)
	}
	defer client.Close(ctx)

	// Os comandos vão todos num pedido, que substitui os que lá estavam, e o aviso é publicado no canal proibido
	const commandsPath = "/applications/100000000000000000/commands"
	expected := []string{"GET /gateway", "PUT " + commandsPath,
		"GET /channels/21/messages", "POST /channels/21/messages"}
	f.mu.Lock()
	defer f.mu.Unlock()
	if !slices.Equal(f.requests, expected) {
		t.Fatalf("Pedidos incorretos. Esperado: %v, Encontrado: %v", expected, f.requests)
	}
	for _, name := range []string{`"name":"teste"`, `"name":"outro"`} {
		if !strings.Contains(f.commands, name) {
			t.Errorf("Falta %s na lista enviada: %s", name, f.commands)
		}
	}
}

// TestGatewayClosedExits confirma que o bot sai com erro quando o Discord recusa a ligação de vez.
// O bot sai com os.Exit, por isso corre noutro processo
func TestGatewayClosedExits(t *testing.T) {
	const child = "NEEI_TEST_GATEWAY_CLOSED"
	if os.Getenv(child) != "" {
		newFakeDiscord(t).closeCode = 4004
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_, _ = Start(ctx, testToken, testConfig())
		<-ctx.Done()
		return
	}

	cmd := exec.Command(os.Args[0], "-test.run=^TestGatewayClosedExits$")
	cmd.Env = append(os.Environ(), child+"=1")
	output, err := cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(output), "Ligação ao Discord perdida.") {
		t.Fatalf("O bot devia ter saído com erro. Erro: %v, Output: %s", err, output)
	}
}
