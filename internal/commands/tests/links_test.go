package tests

import (
	"NEEI-DiscordBot/internal/commands"
	"NEEI-DiscordBot/internal/config"
	"NEEI-DiscordBot/internal/discordtest"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestLinksCommand(t *testing.T) {
	// Criamos uma config dummy
	mockConfig := &config.Config{
		RoleDev:     "roledev",
		RoleDirecao: "roledirecao",
	}

	// Buscamos o comando
	var commandFound commands.BotCommand
	found := false

	// Iteramos sobre os comandos
	for _, cmdConfig := range commands.ComandosLista {
		cmd := cmdConfig(mockConfig)
		if cmd.Definition.Name == "links" {
			commandFound = cmd
			found = true
			break
		}
	}

	// Verifica se o comando foi encontrado
	if !found {
		t.Fatal("O comando 'links' não foi encontrado.")
	}

	// Verifica a descrição
	if commandFound.Definition.Description != "Mostra as secções de links úteis do NEEI-UÉ" {
		t.Fatalf("Descrição incorreta: %s", commandFound.Definition.Description)
	}

	// Verifica se o Handler existe
	if commandFound.Handler == nil {
		t.Fatal("O handler do comando é nulo.")
	}

	// Verifica que não tem roles requeridas (qualquer membro pode usar)
	if len(commandFound.RequiredRoles) != 0 {
		t.Fatalf("O comando links não deve ter roles requeridas, mas tem: %v", commandFound.RequiredRoles)
	}

	// Verifica que não tem opções (comando sem argumentos)
	if len(commandFound.Definition.Options) != 0 {
		t.Fatalf("O comando links não deve ter opções, mas tem: %d", len(commandFound.Definition.Options))
	}

	// Verifica o cooldown
	if commandFound.Cooldown != 5*time.Second {
		t.Fatalf("O cooldown devia ser 5s, mas é: %s", commandFound.Cooldown)
	}

	// Verifica que é ephemeral
	if !commandFound.Ephemeral {
		t.Fatal("O comando links devia ser ephemeral.")
	}
}

func TestGetOrderedSectionKeys(t *testing.T) {
	// Criamos secções de teste
	sections := map[string]commands.LinkSection{
		"links-uteis":    {Title: "Links Úteis"},
		"drives-resumos": {Title: "Drives de Resumos"},
		"genericos":      {Title: "Recursos Genéricos"},
	}

	keys := commands.GetOrderedSectionKeys(sections)

	// Verifica que a ordem está correta
	expectedOrder := []string{"links-uteis", "drives-resumos", "genericos"}
	if len(keys) != len(expectedOrder) {
		t.Fatalf("Esperado %d keys, mas tem: %d", len(expectedOrder), len(keys))
	}

	// Verifica que as keys estão na ordem correta
	for idx, key := range expectedOrder {
		if keys[idx] != key {
			t.Fatalf("Ordem incorreta na posição %d. Esperado: %s, Encontrado: %s", idx, key, keys[idx])
		}
	}
}

// TestLinksHandler verifica o embed e o menu da resposta, e os erros de configuração
func TestLinksHandler(t *testing.T) {
	const linksPath = "/channels/" + testLinksID + "/messages"
	const uteis = "SECCAO: links-uteis\nNome | https://x"
	const genericos = "SECCAO: genericos\nOutro | https://y"

	tests := []struct {
		name        string
		channelID   string
		messages    []string
		wantRead    bool   // deve ler o canal de links
		wantErr     string // vazio: deve mostrar a primeira secção
		wantFooter  string
		wantOptions []string // secções do menu, por ordem
	}{
		{"uma secção", testLinksID, []string{uteis}, true, "", "Secção 1 de 1", []string{"links-uteis"}},
		{"duas secções", testLinksID, []string{genericos, uteis}, true, "", "Secção 1 de 2", []string{"links-uteis", "genericos"}},
		{"sem secções", testLinksID, []string{"Olá!"}, true, "Nenhuma secção encontrada", "", nil},
		{"canal por configurar", "", nil, false, "Canal de links não configurado", "", nil},
		{"canal inválido", "canal", nil, false, "LINKS_CHANNEL_ID inválido", "", nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := discordtest.New(t)
			respondLinks(t, s, tt.messages...)

			runCommand(t, s, &config.Config{LinksChannelID: tt.channelID}, "links")

			want := []string{"PATCH " + replyPath}
			if tt.wantRead {
				want = []string{"GET " + linksPath, "PATCH " + replyPath}
			}
			checkRequests(t, s, want...)

			m := reply(t, s)
			if tt.wantErr != "" {
				if !strings.Contains(m.text(), tt.wantErr) || len(m.Components) != 0 {
					t.Fatalf("Resposta incorreta. Esperado: %q, Encontrado: %+v", tt.wantErr, m)
				}
				return
			}

			// Verifica o embed
			if len(m.Embeds) != 1 {
				t.Fatalf("Esperava um embed, mas encontrou %d", len(m.Embeds))
			}
			embed := m.Embeds[0]
			if embed.Title != "Links Úteis" {
				t.Errorf("Título incorreto. Esperado: 'Links Úteis', Encontrado: '%s'", embed.Title)
			}
			if len(embed.Fields) != 0 || !strings.HasSuffix(embed.Description, "\n\n[Nome](https://x)\n") {
				t.Errorf("Links incorretos: %q", embed.Description)
			}
			if embed.Footer == nil || !strings.HasPrefix(embed.Footer.Text, tt.wantFooter) {
				t.Errorf("Rodapé incorreto. Esperado: %q, Encontrado: %+v", tt.wantFooter, embed.Footer)
			}

			checkLinksMenu(t, readMenu(t, s), "links-uteis", tt.wantOptions...)
		})
	}
}

// TestLinksMenu verifica a escolha de uma secção no menu, mesmo que o canal tenha mudado entretanto
func TestLinksMenu(t *testing.T) {
	const linksPath = "/channels/" + testLinksID + "/messages"
	const uteis = "SECCAO: links-uteis\nNome | https://x"
	const genericos = "SECCAO: genericos\nOutro | https://y"

	tests := []struct {
		name        string
		chosen      string
		messages    []string
		status      int
		wantTitle   string // vazio: deve mostrar o erro
		wantKey     string
		wantNotice  bool
		wantErr     string
		wantOptions []string
	}{
		{"segunda secção", "genericos", []string{genericos, uteis}, 200, "Recursos Genéricos de Informática", "genericos", false, "", []string{"links-uteis", "genericos"}},
		{"primeira secção", "links-uteis", []string{genericos, uteis}, 200, "Links Úteis", "links-uteis", false, "", []string{"links-uteis", "genericos"}},
		{"secção desaparecida", "redes-sociais", []string{genericos}, 200, "Recursos Genéricos de Informática", "genericos", true, "", []string{"genericos"}},
		{"canal sem secções", "links-uteis", nil, 200, "", "", false, "Nenhuma secção encontrada", nil},
		{"canal ilegível", "links-uteis", nil, 403, "", "", false, "Erro ao ler o canal de links", nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := discordtest.New(t)
			respondLinks(t, s, tt.messages...)
			if tt.status != 200 {
				s.Respond(http.MethodGet, linksPath, tt.status, `{"code": 50001, "message": "Missing Access"}`)
			}

			chooseSection(t, s, &config.Config{LinksChannelID: testLinksID}, tt.chosen)
			checkRequests(t, s, "POST "+linksCallbackPath, "GET "+linksPath, "PATCH "+replyPath)

			// 6 confirma a escolha sem criar uma mensagem nova
			if res := readCallback(t, s); res.Type != 6 {
				t.Fatalf("A escolha devia ser confirmada antes de ler o canal, Encontrado: %+v", res)
			}

			m := reply(t, s)
			if tt.wantErr != "" {
				if !strings.Contains(m.text(), tt.wantErr) || len(m.Components) != 0 {
					t.Fatalf("Resposta incorreta. Esperado: %q, Encontrado: %+v", tt.wantErr, m)
				}
				return
			}
			if len(m.Embeds) != 1 || m.Embeds[0].Title != tt.wantTitle {
				t.Fatalf("Esperava a secção %q, Encontrado: %+v", tt.wantTitle, m)
			}
			if strings.Contains(m.Content, "já não está disponível") != tt.wantNotice {
				t.Errorf("Aviso incorreto: %q", m.Content)
			}
			checkLinksMenu(t, readMenu(t, s), tt.wantKey, tt.wantOptions...)

			// O aviso de uma escolha anterior tem de ser apagado
			if r, _ := s.Find(http.MethodPatch, replyPath); !strings.Contains(r.Body, `"content":`) {
				t.Errorf("A resposta devia substituir o texto da mensagem: %s", r.Body)
			}
		})
	}
}
