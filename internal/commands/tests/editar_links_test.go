package tests

import (
	"NEEI-DiscordBot/internal/commands"
	"NEEI-DiscordBot/internal/config"
	"NEEI-DiscordBot/internal/discordtest"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/disgoorg/disgo/discord"
)

const editLinksPath = "/channels/" + testLinksID + "/messages"

// editLinksConfig autoriza o cargo roleBoard
var editLinksConfig = &config.Config{RoleDirecao: roleBoard, LinksChannelID: testLinksID}

// linksMessage é o JSON de uma mensagem do canal de links
func linksMessage(id, authorID, content string) string {
	return fmt.Sprintf(`{"id": %q, "channel_id": %q, "author": {"id": %q}, "content": %q}`, id, testLinksID, authorID, content)
}

func TestEditLinksCommand(t *testing.T) {
	cfg := &config.Config{RoleDev: "roledev", RoleDirecao: "roledirecao", RolePresiDeptec: "rolepresideptec"}
	for _, cmdConfig := range commands.ComandosLista {
		cmd := cmdConfig(cfg)
		if cmd.Definition.Name != "editar-links" {
			continue
		}
		if !cmd.OpensModal || cmd.Handler == nil {
			t.Errorf("O comando devia abrir um formulário: %+v", cmd)
		}
		if want := []string{"roledev", "roledirecao", "rolepresideptec"}; !slices.Equal(cmd.RequiredRoles, want) {
			t.Errorf("Cargos incorretos. Esperado: %q, Encontrado: %q", want, cmd.RequiredRoles)
		}
		if len(cmd.Definition.Options) != 1 {
			t.Fatalf("Devia ter 1 opção, mas tem: %d", len(cmd.Definition.Options))
		}
		opt, ok := cmd.Definition.Options[0].(discord.ApplicationCommandOptionString)
		if !ok || opt.Name != "secao" || !opt.Required {
			t.Fatalf("Opção incorreta: %+v", cmd.Definition.Options[0])
		}
		checkSectionChoices(t, opt)
		return
	}
	t.Fatal("O comando 'editar-links' não foi encontrado.")
}

// TestEditLinksForm verifica o formulário, que tem de ser a primeira resposta
func TestEditLinksForm(t *testing.T) {
	const header = "SECCAO: links-uteis\n"
	const limit = 2000 - len(header)
	// Um link com o tamanho exato do limite
	longest := "Nome | https://" + strings.Repeat("a", limit-len("Nome | https://"))

	tests := []struct {
		name      string
		content   string
		wantValue string
		wantErr   string
	}{
		{"com links", header + "Um|https://a\n\n Dois | https://b ", "Um | https://a\nDois | https://b", ""},
		{"secção nova", "Olá!", "", ""},
		{"no limite", header + longest, longest, ""},
		{"longa demais", header + longest + "a", "", fmt.Sprintf("têm %d caracteres e o formulário só aceita %d", limit+1, limit)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := discordtest.New(t)
			s.Respond(http.MethodGet, editLinksPath, http.StatusOK, "["+linksMessage("8", testModID, tt.content)+"]")
			runCommand(t, s, editLinksConfig, "editar-links", stringOption("secao", "links-uteis"))
			checkRequests(t, s, "GET "+editLinksPath, "POST "+linksCallbackPath)

			res := readCallback(t, s)
			if tt.wantErr != "" {
				link := "https://discord.com/channels/" + testGuildID + "/" + testLinksID + "/8"
				if res.Type != 4 || res.Data.Flags != 64 || !strings.Contains(res.Data.Content, tt.wantErr) || !strings.Contains(res.Data.Content, link) {
					t.Fatalf("Esperava o aviso %q, Encontrado: %+v", tt.wantErr, res)
				}
				return
			}
			if res.Type != 9 || res.Data.CustomID != "editar-links:links-uteis:"+linksHash(tt.wantValue) || res.Data.Title != "Editar Links Úteis" || len(res.Data.Components) != 1 {
				t.Fatalf("Formulário incorreto: %+v", res)
			}
			input := res.Data.Components[0].Component
			if input.Value != tt.wantValue || input.MaxLength != limit || !input.Required || input.Style != 2 || input.CustomID != "links" {
				t.Errorf("Campo incorreto: %+v", input)
			}
		})
	}
}

// TestEditLinksFormErrors verifica os avisos quando o canal de links não pode ser lido
func TestEditLinksFormErrors(t *testing.T) {
	tests := []struct {
		name    string
		channel string
		delay   time.Duration
		status  int
		want    string
	}{
		{"canal por configurar", "", 0, 200, "Canal de links não configurado"},
		{"canal inválido", "canal", 0, 200, "LINKS_CHANNEL_ID inválido"},
		{"sem acesso", testLinksID, 0, 403, "Erro ao ler o canal de links"},
		{"Discord lento", testLinksID, 2500 * time.Millisecond, 200, "demorou demasiado"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := discordtest.New(t)
			s.Respond(http.MethodGet, editLinksPath, tt.status, "[]")
			s.After(http.MethodGet, editLinksPath, func() { time.Sleep(tt.delay) })

			start := time.Now()
			runCommand(t, s, &config.Config{LinksChannelID: tt.channel}, "editar-links", stringOption("secao", "links-uteis"))
			if elapsed := time.Since(start); elapsed > 2400*time.Millisecond {
				t.Errorf("A resposta demorou %s e o Discord só espera 3 segundos.", elapsed)
			}
			if res := readCallback(t, s); res.Type != 4 || res.Data.Flags != 64 || !strings.Contains(res.Data.Content, tt.want) {
				t.Errorf("Esperava o aviso %q, Encontrado: %+v", tt.want, res)
			}
		})
	}
}

// TestSubmitLinks verifica qual a mensagem em que os links são guardados
func TestSubmitLinks(t *testing.T) {
	const old = "SECCAO: genericos\nAntigo | https://x"
	const newNotice = "escrita por outra pessoa"

	tests := []struct {
		name       string
		messages   []string
		original   string // links da secção quando o formulário abriu
		wantSave   string
		wantID     string
		wantNotice bool
	}{
		{"canal vazio", nil, "", "POST " + editLinksPath, "77", false},
		{"mensagem do bot", []string{linksMessage("8", testAppID, old)}, "Antigo | https://x", "PATCH " + editLinksPath + "/8", "8", false},
		{"mensagem de uma pessoa", []string{linksMessage("8", testModID, old)}, "Antigo | https://x", "POST " + editLinksPath, "77", true},
		{"pessoa depois do bot", []string{linksMessage("9", testModID, old), linksMessage("8", testAppID, old)}, "Antigo | https://x", "POST " + editLinksPath, "77", true},
		{"bot depois da pessoa", []string{linksMessage("8", testAppID, old), linksMessage("7", testModID, old)}, "Antigo | https://x", "PATCH " + editLinksPath + "/8", "8", false},
		{"outra secção do bot", []string{linksMessage("8", testAppID, "SECCAO: links-uteis\nA | https://a")}, "", "POST " + editLinksPath, "77", false},
		// O bot ignora mensagens sem links, por isso a que conta é a anterior
		{"pessoa sem links depois do bot", []string{linksMessage("9", testModID, "SECCAO: genericos\nolá"), linksMessage("8", testAppID, old)}, "Antigo | https://x", "PATCH " + editLinksPath + "/8", "8", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := discordtest.New(t)
			s.Respond(http.MethodGet, editLinksPath, http.StatusOK, "["+strings.Join(tt.messages, ",")+"]")
			s.Respond(http.MethodPost, editLinksPath, http.StatusOK, `{"id": "77"}`)

			submitLinksForm(t, s, editLinksConfig, roleBoard, "genericos", tt.original, "\n Um|https://a.pt/x?y=1#z \r\n\r\nC++ (avançado) @everyone | http://b.pt\n")
			checkRequests(t, s, "POST "+linksCallbackPath, "GET "+editLinksPath, tt.wantSave, "PATCH "+replyPath)
			if res := readCallback(t, s); res.Type != 5 || res.Data.Flags != 64 {
				t.Errorf("Esperava uma resposta deferida e ephemeral, Encontrado: %+v", res)
			}

			method, path, _ := strings.Cut(tt.wantSave, " ")
			r, _ := s.Find(method, path)
			var saved struct {
				Content  string `json:"content"`
				Flags    int    `json:"flags"`
				Mentions struct {
					Parse []string `json:"parse"`
				} `json:"allowed_mentions"`
			}
			if err := json.Unmarshal([]byte(r.Body), &saved); err != nil {
				t.Fatal(err)
			}
			if want := "SECCAO: genericos\nUm | https://a.pt/x?y=1#z\nC++ (avançado) @everyone | http://b.pt"; saved.Content != want {
				t.Errorf("Mensagem incorreta. Esperado: %q, Encontrado: %q", want, saved.Content)
			}
			if saved.Flags != 4 {
				t.Errorf("As pré-visualizações deviam estar desligadas, Encontrado: %d", saved.Flags)
			}
			if saved.Mentions.Parse == nil || len(saved.Mentions.Parse) != 0 {
				t.Errorf("A mensagem não devia mencionar ninguém: %s", r.Body)
			}

			checkReply(t, s, commands.ColorSuccess, "Recursos Genéricos de Informática", "/publicar-links",
				"https://discord.com/channels/"+testGuildID+"/"+testLinksID+"/"+tt.wantID+")")
			if got := strings.Contains(reply(t, s).text(), newNotice); got != tt.wantNotice {
				t.Errorf("Aviso da mensagem nova incorreto: %q", reply(t, s).text())
			}

			// O que foi guardado tem de ser lido da mesma forma
			links := commands.ParseLinksFromMessages([]discord.Message{{Content: saved.Content}})["genericos"].Links
			if want := []commands.LinkItem{{Name: "Um", URL: "https://a.pt/x?y=1#z"}, {Name: "C++ (avançado) @everyone", URL: "http://b.pt"}}; !slices.Equal(links, want) {
				t.Errorf("Links lidos incorretos: %+v", links)
			}
		})
	}
}

// TestSubmitLinksInvalid verifica que uma linha errada não é guardada e que o texto é devolvido
func TestSubmitLinksInvalid(t *testing.T) {
	const good = "Bom | https://a\n\n" // a linha errada é a terceira
	tests := []struct {
		name, text string
		want       []string
	}{
		{"sem separador", good + "Nome https://x", []string{"Linha 3: falta o `|`"}},
		{"sem nome", good + " | https://x", []string{"Linha 3: falta o nome"}},
		{"sem endereço", good + "Nome | ", []string{"Linha 3: falta o endereço"}},
		{"nome com parênteses retos", good + "Nome [2] | https://x", []string{"Linha 3: o nome não pode ter"}},
		{"nome com barra no fim", good + `Nome\ | https://x`, []string{"Linha 3: o nome não pode ter"}},
		{"endereço com parênteses", good + "Nome | https://x/a_(b)", []string{"Linha 3: o endereço não pode ter", "%28"}},
		{"endereço com espaço", good + "Nome | https://x/a b", []string{"Linha 3: o endereço não pode ter espaços"}},
		{"sem esquema", good + "Nome | exemplo.pt", []string{"Linha 3: o endereço tem de ser completo"}},
		{"outro esquema", good + "Nome | ftp://exemplo.pt", []string{"Linha 3: o endereço tem de ser completo"}},
		{"javascript", good + "Nome | javascript:alert`1`", []string{"Linha 3: o endereço tem de ser completo"}},
		{"sem domínio", good + "Nome | https:///x", []string{"Linha 3: o endereço tem de ser completo"}},
		{"só o porto", good + "Nome | https://:80", []string{"Linha 3: o endereço tem de ser completo"}},
		{"dois erros", "Nome\n" + good + "a|b", []string{"Linha 1: falta", "Linha 4: o endereço"}},
		{"vazio", " \n \n", []string{"não tem nenhum link"}},
		{"muitos erros", strings.TrimSuffix(strings.Repeat("a\n", 990), "\n"), []string{"Linha 10:", "E mais 980 linhas com erros."}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := discordtest.New(t)
			submitLinksForm(t, s, editLinksConfig, roleBoard, "genericos", "", tt.text)
			checkRequests(t, s, "POST "+linksCallbackPath, "PATCH "+replyPath)
			checkReply(t, s, commands.ColorWarning, append(tt.want, "Nada foi guardado", "```\n"+tt.text+"\n```")...)
			if strings.Contains(reply(t, s).text(), "Linha 11:") {
				t.Error("Só deviam aparecer os primeiros 10 erros.")
			}
		})
	}
}

// TestSubmitLinksCodeBlock verifica que o texto não consegue sair do bloco de código
func TestSubmitLinksCodeBlock(t *testing.T) {
	s := discordtest.New(t)
	submitLinksForm(t, s, editLinksConfig, roleBoard, "genericos", "", "a ``` b")
	if text := reply(t, s).text(); strings.Count(text, "```") != 2 {
		t.Errorf("O bloco de código fecha antes do fim: %q", text)
	}
}

// TestSubmitLinksTooLong verifica um texto que só passa o limite depois de levar os espaços à volta do "|"
func TestSubmitLinksTooLong(t *testing.T) {
	const limit = 2000 - len("SECCAO: genericos\n")
	text := "a|https://" + strings.Repeat("x", limit-len("a|https://"))

	s := discordtest.New(t)
	submitLinksForm(t, s, editLinksConfig, roleBoard, "genericos", "", text)
	checkRequests(t, s, "POST "+linksCallbackPath, "PATCH "+replyPath)
	checkReply(t, s, commands.ColorWarning, "Retira pelo menos 2 caracteres.", text)
}

// TestSubmitLinksFailures verifica que o texto é devolvido quando o Discord recusa um pedido
func TestSubmitLinksFailures(t *testing.T) {
	const text = "Um | https://a"
	bot := linksMessage("8", testAppID, "SECCAO: genericos\nAntigo | https://x")
	const forbidden = `{"code": 50013, "message": "Missing Permissions"}`

	tests := []struct {
		name, method, path string
		history            string
		want               string
	}{
		{"ler", http.MethodGet, editLinksPath, "", "Erro ao ler o canal de links"},
		{"criar", http.MethodPost, editLinksPath, "[]", "<#" + testLinksID + ">"},
		{"editar", http.MethodPatch, editLinksPath + "/8", "[" + bot + "]", "<#" + testLinksID + ">"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := discordtest.New(t)
			s.Respond(http.MethodGet, editLinksPath, http.StatusOK, tt.history)
			s.Respond(tt.method, tt.path, http.StatusForbidden, forbidden)
			original := ""
			if tt.name == "editar" {
				original = "Antigo | https://x"
			}
			submitLinksForm(t, s, editLinksConfig, roleBoard, "genericos", original, text)
			checkReply(t, s, commands.ColorError, "Nada foi guardado", tt.want, "```\n"+text+"\n```")
		})
	}
}

// TestSubmitLinksRefused verifica quem perdeu o cargo com o formulário aberto e uma secção que já não existe
func TestSubmitLinksRefused(t *testing.T) {
	s := discordtest.New(t)
	submitLinksForm(t, s, editLinksConfig, roleMember, "genericos", "", "Um | https://a")
	checkRequests(t, s, "POST "+linksCallbackPath)
	if res := readCallback(t, s); res.Type != 4 || res.Data.Flags != 64 || res.Data.Content != "Acesso restrito aos cargos autorizados." {
		t.Errorf("Esperava uma recusa, Encontrado: %+v", res)
	}

	s = discordtest.New(t)
	submitLinksForm(t, s, editLinksConfig, roleBoard, "outra", "", "Um | https://a")
	checkRequests(t, s, "POST "+linksCallbackPath, "PATCH "+replyPath)
	checkReply(t, s, commands.ColorError, "já não existe", "Um | https://a")
}

// TestSubmitLinksChanged verifica que as mudanças de outra pessoa não são apagadas
func TestSubmitLinksChanged(t *testing.T) {
	const limit = 2000 - len("SECCAO: genericos\n")
	longest := "a | https://" + strings.Repeat("x", limit-len("a | https://"))
	const url = "https://discord.com/channels/" + testGuildID + "/" + testLinksID + "/8"

	for _, tt := range []struct {
		name, now, text string
		want            []string
	}{
		{"mudou", "Novo | https://n", "Um | https://a", []string{"Está assim agora", url, "```\nNovo | https://n\n```"}},
		{"foi apagada", "", "Um | https://a", []string{"Agora não tem nenhum link."}},
		{"textos no limite", longest, longest, []string{longest}},
		{"não cabe na resposta", longest + "\n" + longest, longest, []string{"mais links do que cabem aqui", url}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := discordtest.New(t)
			s.Respond(http.MethodGet, editLinksPath, http.StatusOK, "["+linksMessage("8", testAppID, "SECCAO: genericos\n"+tt.now)+"]")
			submitLinksForm(t, s, editLinksConfig, roleBoard, "genericos", "Antigo | https://x", tt.text)

			// Nada pode ser guardado
			checkRequests(t, s, "POST "+linksCallbackPath, "GET "+editLinksPath, "PATCH "+replyPath)
			m := reply(t, s)
			for _, part := range append(tt.want, "Nada foi guardado") {
				if !strings.Contains(m.text(), part) {
					t.Errorf("Falta %q em: %q", part, m.text())
				}
			}
			checkReturnedText(t, m, "O teu texto, para copiares", tt.text)
		})
	}
}

// TestSubmitLinksConcurrent verifica que dois formulários enviados ao mesmo tempo não se apagam um ao outro
func TestSubmitLinksConcurrent(t *testing.T) {
	s := discordtest.New(t)
	s.Respond(http.MethodGet, editLinksPath, http.StatusOK, "["+linksMessage("8", testAppID, "SECCAO: genericos\nA | https://a")+"]")
	s.After(http.MethodPatch, editLinksPath+"/8", func() {
		s.Respond(http.MethodGet, editLinksPath, http.StatusOK, "["+linksMessage("8", testAppID, "SECCAO: genericos\nB | https://b")+"]")
	})

	var group sync.WaitGroup
	for range 4 {
		group.Go(func() {
			submitLinksForm(t, s, editLinksConfig, roleBoard, "genericos", "A | https://a", "B | https://b")
		})
	}
	group.Wait()

	saved := 0
	for _, r := range s.Requests() {
		if r.Method == http.MethodPatch && r.Path == editLinksPath+"/8" {
			saved++
		}
	}
	if saved != 1 {
		t.Errorf("Só um dos formulários devia ser guardado, foram %d.", saved)
	}
}
