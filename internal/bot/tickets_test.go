package bot

import (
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
	if len(res.Data.Components) != 1 {
		t.Fatalf("Esperado 1 componente no modal, Encontrado: %+v", res.Data.Components)
	}

	// O Discord exige que o campo de texto esteja dentro de um label
	label := res.Data.Components[0]
	if label.Type != 18 || label.Label != "Descreva o seu problema:" || label.Component == nil {
		t.Fatalf("Label incorreto: %+v", label)
	}
	expected := component{Type: 4, CustomID: "ticketReason", Style: 2, Required: true, MinLength: 10, MaxLength: 2000}
	if !reflect.DeepEqual(*label.Component, expected) {
		t.Fatalf("Campo de texto incorreto. Esperado: %+v, Encontrado: %+v", expected, *label.Component)
	}
}

func TestTicketCloseButton(t *testing.T) {
	t.Run("apaga o canal", func(t *testing.T) {
		s := discordtest.New(t)
		buttonHandler(testConfig())(s.Component(t, button("ticketCloseButton")))

		if _, ok := s.Find("DELETE", "/channels/"+channelID); !ok || len(s.Requests()) != 1 {
			t.Fatalf("Esperava só o pedido para apagar o canal, Encontrado: %+v", s.Requests())
		}
	})

	t.Run("avisa quando falha", func(t *testing.T) {
		s := discordtest.New(t)
		s.Respond("DELETE", "/channels/"+channelID, 403, `{"code": 50013, "message": "Missing Permissions"}`)
		buttonHandler(testConfig())(s.Component(t, button("ticketCloseButton")))

		if res := body[response](t, s, "POST", callbackPath); res.Data.Content != "Erro interno do bot." || res.Data.Flags != 64 {
			t.Fatalf("Resposta incorreta: %+v", res)
		}
	})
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
	s.Respond("GET", "/channels/"+channelID, 200, fmt.Sprintf(`{"id": %q, "type": 0, "guild_id": %q, "name": "tickets", "parent_id": %s}`, channelID, serverID, parentID))
	s.Respond("GET", channelsPath, 200, channels)
	s.Respond("POST", channelsPath, 201, `{"id": "50", "type": 0, "guild_id": "10", "name": "ticket-ana"}`)

	modalHandler(cfg)(s.Modal(t, interaction(5, fmt.Sprintf(`{
		"custom_id": "ticketCreationModal",
		"components": [{"type": 18, "id": 1, "component": {"type": 4, "id": 2, "custom_id": "ticketReason", "value": %q}}]
	}`, ticketDescription))))
	expectDeferred(t, s, 64)
	return s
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
				{serverID, 0, "0", "1024"},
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
			if first.Content != "@here" || len(first.Embeds) != 1 || !strings.Contains(first.Embeds[0].Description, ticketDescription) {
				t.Fatalf("Mensagem inicial incorreta: %+v", first)
			}
			if len(first.Components) != 1 || len(first.Components[0].Components) != 1 || first.Components[0].Components[0].CustomID != "ticketCloseButton" {
				t.Fatalf("A mensagem inicial devia ter o botão de fechar: %+v", first.Components)
			}

			if res := body[message](t, s, "PATCH", originalPath); res.Content != "Ticket criado com sucesso! Dirige-te ao canal <#50>." {
				t.Fatalf("Resposta final incorreta: %q", res.Content)
			}
		})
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
			if res := body[message](t, s, "PATCH", originalPath); res.Content != tt.expected {
				t.Fatalf("Resposta incorreta. Esperado: %q, Encontrado: %q", tt.expected, res.Content)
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
