package bot

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"

	"NEEI-DiscordBot/internal/config"
	"NEEI-DiscordBot/internal/discordtest"
)

const ticketDescription = "Não consigo falar no canal de voz."

func TestTicketCreateButton(t *testing.T) {
	s := discordtest.New(t)
	buttonHandler(testConfig())(s.Component(t, button("ticketCreateButton")))

	res := body[response](t, s, "POST", callbackPath)
	if res.Type != 9 || res.Data.CustomID != "ticketCreationModal" || res.Data.Title != "Criar Ticket" {
		t.Fatalf("Modal incorreto: %+v", res)
	}
	if len(res.Data.Components) != 2 {
		t.Fatalf("Esperado 2 componentes no modal, Encontrado: %+v", res.Data.Components)
	}

	// O Discord exige que os campos estejam dentro de labels
	subject := res.Data.Components[0]
	if subject.Type != 18 || subject.Label != "Assunto" || subject.Component == nil {
		t.Fatalf("Label do assunto incorreto: %+v", subject)
	}
	if c := *subject.Component; c.Type != 3 || c.CustomID != "ticketSubject" || !c.Required {
		t.Fatalf("Menu do assunto incorreto: %+v", c)
	}
	r, _ := s.Find("POST", callbackPath)
	for _, option := range []string{"Ajuda", "Sugestão", "Denúncia"} {
		if !strings.Contains(r.Body, fmt.Sprintf(`"value":%q`, option)) {
			t.Errorf("Falta o assunto %q: %s", option, r.Body)
		}
	}

	label := res.Data.Components[1]
	if label.Type != 18 || label.Label != "Descreve o teu problema:" || label.Component == nil {
		t.Fatalf("Label incorreto: %+v", label)
	}
	expected := component{Type: 4, CustomID: "ticketReason", Style: 2, Required: true, MinLength: 10, MaxLength: 2000}
	if !reflect.DeepEqual(*label.Component, expected) {
		t.Fatalf("Campo de texto incorreto. Esperado: %+v, Encontrado: %+v", expected, *label.Component)
	}
}

func TestUnknownCustomID(t *testing.T) {
	t.Run("botão", func(t *testing.T) {
		s := discordtest.New(t)
		buttonHandler(testConfig())(s.Component(t, button("outro")))
		expectEphemeral(t, s, "Ação desconhecida.")
	})
	t.Run("modal", func(t *testing.T) {
		s := discordtest.New(t)
		modalHandler(testConfig())(s.Modal(t, interaction(5, `{"custom_id": "outro", "components": []}`)))
		expectEphemeral(t, s, "Ação desconhecida.")
	})
}

// submitTestTicket submete o formulário num canal da categoria dada, num servidor com estes canais
func submitTestTicket(t *testing.T, cfg *config.Config, parentID, channels string) *discordtest.Server {
	t.Helper()
	s := discordtest.New(t)
	submitTestTicketTo(t, s, cfg, parentID, channels)
	return s
}

func submitTestTicketTo(t *testing.T, s *discordtest.Server, cfg *config.Config, parentID, channels string) {
	t.Helper()
	s.Respond("GET", "/channels/"+channelID, 200, fmt.Sprintf(`{"id": %q, "type": 0, "guild_id": %q, "name": "tickets", "parent_id": %s}`, channelID, serverID, parentID))
	s.Respond("GET", channelsPath, 200, channels)
	s.Respond("POST", channelsPath, 201, `{"id": "50", "type": 0, "guild_id": "10", "name": "ticket-ana"}`)

	modalHandler(cfg)(s.Modal(t, interaction(5, fmt.Sprintf(`{
		"custom_id": "ticketCreationModal",
		"components": [
			{"type": 18, "id": 1, "component": {"type": 3, "id": 2, "custom_id": "ticketSubject", "values": ["Denúncia"]}},
			{"type": 18, "id": 3, "component": {"type": 4, "id": 4, "custom_id": "ticketReason", "value": %q}}
		]
	}`, ticketDescription))))
	expectDeferred(t, s, 64)
}

func TestTicketCreated(t *testing.T) {
	// Cada caso é um servidor em que o utilizador ainda pode abrir o ticket
	tests := []struct {
		name, parentID, channels string
	}{
		{"sem outros tickets", `"30"`, `[]`},
		{"ticket de outra pessoa", `"30"`, `[{"id": "51", "type": 0, "guild_id": "10", "name": "ticket-rui", "parent_id": "30"}]`},
		{"ticket noutra categoria", `"30"`, `[{"id": "51", "type": 0, "guild_id": "10", "name": "ticket-ana", "parent_id": "31"}]`},
		{"ticket fora de categorias", `"30"`, `[{"id": "51", "type": 0, "guild_id": "10", "name": "ticket-ana", "parent_id": null}]`},
		{"ticket antigo de quem tinha o mesmo nome", `"30"`, `[{"id": "51", "type": 0, "guild_id": "10", "name": "ticket-ana", "topic": "Ticket do utilizador 41", "parent_id": "30"}]`},
		{"botão fora de categorias", `null`, `[{"id": "51", "type": 0, "guild_id": "10", "name": "ticket-ana", "parent_id": "30"}]`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := submitTestTicket(t, testConfig(), tt.parentID, tt.channels)

			type overwrite struct {
				ID    string `json:"id"`
				Type  int    `json:"type"`
				Allow string `json:"allow"`
				Deny  string `json:"deny"`
			}
			channel := body[struct {
				Name       string      `json:"name"`
				Topic      string      `json:"topic"`
				Type       int         `json:"type"`
				ParentID   string      `json:"parent_id"`
				Overwrites []overwrite `json:"permission_overwrites"`
			}](t, s, "POST", channelsPath)

			expectedParent := categoryID
			if tt.parentID == "null" {
				expectedParent = ""
			}
			if channel.Name != "ticket-ana" || channel.Topic != "Ticket do utilizador 40" || channel.Type != 0 || channel.ParentID != expectedParent {
				t.Fatalf("Canal incorreto: %+v", channel)
			}

			// 1024 é ver o canal, 68608 é ver o canal, enviar mensagens e ler o histórico
			expected := []overwrite{
				{serverID, 0, "0", "103079216128"},      // ver o canal e criar tópicos
				{"100000000000000000", 1, "68608", "0"}, // o próprio bot
				{userID, 1, "68608", "0"},
				{"101", 0, "68608", "0"},
				{"102", 0, "68608", "0"},
				{"103", 0, "68608", "0"},
				{"104", 0, "68608", "0"},
			}
			if !reflect.DeepEqual(channel.Overwrites, expected) {
				t.Fatalf("Permissões incorretas. Esperado: %+v, Encontrado: %+v", expected, channel.Overwrites)
			}

			first := body[message](t, s, "POST", "/channels/50/messages")
			if first.Content != "@here <@40> <@&103> <@&104>" || len(first.Embeds) != 1 || !strings.Contains(first.Embeds[0].Description, ticketDescription) ||
				!strings.Contains(first.Embeds[0].Description, "**Assunto:** Denúncia") {
				t.Fatalf("Mensagem inicial incorreta: %+v", first)
			}
			expectMentions(t, s, []string{"103", "104"})
			if len(first.Components) != 1 || len(first.Components[0].Components) != 1 || first.Components[0].Components[0].CustomID != "ticketCloseButton" {
				t.Fatalf("A mensagem inicial devia ter o botão de fechar: %+v", first.Components)
			}

			if res := body[message](t, s, "PATCH", originalPath); res.text() != "Ticket criado com sucesso! Dirige-te ao canal <#50>." {
				t.Fatalf("Resposta final incorreta: %q", res.text())
			}
		})
	}
}

// expectMentions verifica que a mensagem inicial só pode avisar quem abriu o ticket, estes cargos e, com o @here, quem está online
func expectMentions(t *testing.T, s *discordtest.Server, roles []string) {
	t.Helper()
	type mentions struct {
		Parse []string `json:"parse"`
		Roles []string `json:"roles"`
		Users []string `json:"users"`
	}
	got := body[struct {
		AllowedMentions mentions `json:"allowed_mentions"`
	}](t, s, "POST", "/channels/50/messages").AllowedMentions
	if expected := (mentions{[]string{"everyone"}, roles, []string{userID}}); !reflect.DeepEqual(got, expected) {
		t.Fatalf("Menções incorretas. Esperado: %+v, Encontrado: %+v", expected, got)
	}
}

// TestTicketEmptyRoles verifica que um cargo por configurar não impede a criação do ticket
func TestTicketEmptyRoles(t *testing.T) {
	for _, tt := range []struct {
		name, presi, vice, content string
		roles                      []string
	}{
		{"sem vice-presidente", "103", "", "@here <@40> <@&103>", []string{"103"}},
		{"sem nenhum", "", "", "@here <@40>", []string{}},
		{"o mesmo cargo nos dois", "103", "103", "@here <@40> <@&103>", []string{"103"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := testConfig()
			cfg.RolePresiApe, cfg.RoleVicePresiApe = tt.presi, tt.vice
			s := submitTestTicket(t, cfg, `"30"`, `[]`)

			overwrites := body[struct {
				Overwrites []struct{} `json:"permission_overwrites"`
			}](t, s, "POST", channelsPath).Overwrites
			if expected := 5 + len(tt.roles); len(overwrites) != expected {
				t.Errorf("Esperadas %d permissões, Encontradas: %d", expected, len(overwrites))
			}
			if first := body[message](t, s, "POST", "/channels/50/messages"); first.Content != tt.content {
				t.Errorf("Menções incorretas: %q", first.Content)
			}
			expectMentions(t, s, tt.roles)
		})
	}
}

// TestTicketFirstMessageFails verifica que a pessoa sabe que o pedido não foi publicado e recupera o texto
func TestTicketFirstMessageFails(t *testing.T) {
	s := discordtest.New(t)
	s.Respond("POST", "/channels/50/messages", 403, `{"code": 50013, "message": "Missing Permissions"}`)
	submitTestTicketTo(t, s, testConfig(), `"30"`, `[]`)

	res := body[message](t, s, "PATCH", originalPath).text()
	if !strings.Contains(res, "<#50>") || !strings.Contains(res, "não consegui publicar") || !strings.Contains(res, ticketDescription) {
		t.Fatalf("Resposta incorreta: %q", res)
	}
}

func TestTicketRefused(t *testing.T) {
	const alreadyOpen = "Já tens um ticket aberto. Por favor fecha o ticket atual antes de abrir um novo."
	invalidRole := testConfig()
	invalidRole.RolePresiApe = "invalido"

	tests := []struct {
		name, parentID, channels string
		cfg                      *config.Config
		expected                 string
	}{
		{"já existe na categoria", `"30"`, `[{"id": "51", "type": 0, "guild_id": "10", "name": "ticket-ana", "parent_id": "30"}]`, testConfig(), alreadyOpen},
		{"já existe com o nome alterado", `"30"`, `[{"id": "51", "type": 0, "guild_id": "10", "name": "ticket-outro", "topic": "Ticket do utilizador 40", "parent_id": "30"}]`, testConfig(), alreadyOpen},
		{"já existe com o tópico editado pela equipa", `"30"`, `[{"id": "51", "type": 0, "guild_id": "10", "name": "ticket-ana", "topic": "A tratar pelo Rui", "parent_id": "30"}]`, testConfig(), alreadyOpen},
		{"já existe fora de categorias", `null`, `[{"id": "51", "type": 0, "guild_id": "10", "name": "ticket-ana", "parent_id": null}]`, testConfig(), alreadyOpen},
		{"cargo inválido na config", `"30"`, `[]`, invalidRole, "Ocorreu um erro ao criar o ticket. Por favor tenta novamente mais tarde."},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := submitTestTicket(t, tt.cfg, tt.parentID, tt.channels)
			if _, created := s.Find("POST", channelsPath); created {
				t.Fatal("O canal não devia ter sido criado.")
			}
			if res := body[message](t, s, "PATCH", originalPath); !strings.HasPrefix(res.text(), tt.expected) || !strings.Contains(res.text(), "```\n"+ticketDescription+"\n```") {
				t.Fatalf("Resposta incorreta. Esperado: %q, Encontrado: %q", tt.expected, res.text())
			}
		})
	}
}

// TestTicketConcurrent verifica que dois formulários enviados ao mesmo tempo só abrem um ticket
func TestTicketConcurrent(t *testing.T) {
	s := discordtest.New(t)
	s.Respond("GET", "/channels/"+channelID, 200, `{"id": "20", "type": 0, "guild_id": "10", "name": "tickets", "parent_id": "30"}`)
	s.Respond("GET", channelsPath, 200, `[]`)
	created := `{"id": "50", "type": 0, "guild_id": "10", "name": "ticket-ana", "topic": "Ticket do utilizador 40", "parent_id": "30"}`
	s.Respond("POST", channelsPath, 201, created)
	s.After("POST", channelsPath, func() { s.Respond("GET", channelsPath, 200, "["+created+"]") })

	payload := interaction(5, `{"custom_id": "ticketCreationModal", "components": [{"type": 18, "id": 1, "component": {"type": 4, "id": 2, "custom_id": "ticketReason", "value": "Não consigo falar."}}]}`)
	var group sync.WaitGroup
	for range 5 {
		e := s.Modal(t, payload)
		group.Go(func() { modalHandler(testConfig())(e) })
	}
	group.Wait()

	count := 0
	for _, r := range s.Requests() {
		if r.Method == "POST" && r.Path == channelsPath {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("Devia abrir um ticket, abriu %d", count)
	}
}

// TestTicketFailuresReturnText verifica que a pessoa nunca perde o que escreveu, mesmo com o texto mais longo
func TestTicketFailuresReturnText(t *testing.T) {
	for _, tt := range []struct{ name, method, path string }{
		{"ler o canal", "GET", "/channels/" + channelID},
		{"ler os canais", "GET", channelsPath},
		{"criar o canal", "POST", channelsPath},
		{"publicar o pedido", "POST", "/channels/50/messages"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := discordtest.New(t)
			s.Respond("GET", "/channels/"+channelID, 200, `{"id": "20", "type": 0, "guild_id": "10", "name": "tickets"}`)
			s.Respond("GET", channelsPath, 200, `[]`)
			s.Respond("POST", channelsPath, 201, `{"id": "50", "type": 0, "guild_id": "10", "name": "ticket-ana"}`)
			s.Respond(tt.method, tt.path, 500, `{"code": 0, "message": "erro"}`)
			text := strings.Repeat("ã", 2000)
			modalHandler(testConfig())(s.Modal(t, interaction(5, fmt.Sprintf(`{"custom_id": "ticketCreationModal", "components": [
				{"type": 18, "id": 1, "component": {"type": 4, "id": 2, "custom_id": "ticketReason", "value": %q}}]}`, text))))

			if res := body[message](t, s, "PATCH", originalPath).text(); !strings.Contains(res, text) || len([]rune(res)) > 4096 {
				t.Fatalf("O texto devia ser devolvido: %q", res)
			}
		})
	}
}

// TestTicketThreadsForbidden verifica que um bot sem permissão para criar tópicos ainda abre tickets
func TestTicketThreadsForbidden(t *testing.T) {
	s := discordtest.New(t)
	s.Respond("GET", "/channels/"+channelID, 200, `{"id": "20", "type": 0, "guild_id": "10", "name": "tickets"}`)
	s.Respond("GET", channelsPath, 200, `[]`)
	s.Respond("POST", channelsPath, 403, `{"code": 50013, "message": "Missing Permissions"}`)
	s.After("POST", channelsPath, func() {
		s.Respond("POST", channelsPath, 201, `{"id": "50", "type": 0, "guild_id": "10", "name": "ticket-ana"}`)
	})
	modalHandler(testConfig())(s.Modal(t, interaction(5, `{"custom_id": "ticketCreationModal", "components": []}`)))

	var denied []string
	for _, r := range s.Requests() {
		if r.Method == "POST" && r.Path == channelsPath {
			var channel struct {
				Overwrites []struct {
					Deny string `json:"deny"`
				} `json:"permission_overwrites"`
			}
			if err := json.Unmarshal([]byte(r.Body), &channel); err != nil {
				t.Fatal(err)
			}
			denied = append(denied, channel.Overwrites[0].Deny)
		}
	}
	if !reflect.DeepEqual(denied, []string{"103079216128", "1024"}) {
		t.Fatalf("Permissões negadas incorretas: %q", denied)
	}
	if res := body[message](t, s, "PATCH", originalPath).text(); !strings.HasPrefix(res, "Ticket criado") {
		t.Fatalf("Resposta incorreta: %q", res)
	}
}

// TestTicketFromThread verifica que um botão antigo num tópico abre o ticket na categoria do canal
func TestTicketFromThread(t *testing.T) {
	s := discordtest.New(t)
	s.Respond("GET", "/channels/"+channelID, 200, `{"id": "20", "type": 11, "guild_id": "10", "name": "tópico", "parent_id": "25", "thread_metadata": {"archive_timestamp": "2026-12-25T10:00:00Z"}}`)
	s.Respond("GET", "/channels/25", 200, `{"id": "25", "type": 0, "guild_id": "10", "name": "apoio", "parent_id": "30"}`)
	s.Respond("GET", channelsPath, 200, `[]`)
	s.Respond("POST", channelsPath, 201, `{"id": "50", "type": 0, "guild_id": "10", "name": "ticket-ana"}`)
	modalHandler(testConfig())(s.Modal(t, interaction(5, `{"custom_id": "ticketCreationModal", "components": []}`)))

	channel := body[struct {
		ParentID string `json:"parent_id"`
	}](t, s, "POST", channelsPath)
	if channel.ParentID != categoryID {
		t.Fatalf("Categoria incorreta: %q", channel.ParentID)
	}
}
