package tests

import (
	"NEEI-DiscordBot/internal/commands"
	"NEEI-DiscordBot/internal/config"
	"NEEI-DiscordBot/internal/discordtest"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/disgoorg/disgo/discord"
)

// callbackPath recebe a primeira resposta às interações
const callbackPath = "/interactions/600000000000000000/token/callback"

// modal contém os campos verificados dos formulários que o bot abre
type modal struct {
	CustomID   string `json:"custom_id"`
	Components []struct {
		Label     string `json:"label"`
		Component struct {
			Type      discord.ComponentType `json:"type"`
			CustomID  string                `json:"custom_id"`
			Style     int                   `json:"style"`
			Value     string                `json:"value"`
			Required  bool                  `json:"required"`
			MaxLength int                   `json:"max_length"`
		} `json:"component"`
	} `json:"components"`
}

// modalCallback é a primeira resposta do bot a uma interação
type modalCallback[T any] struct {
	Type int `json:"type"`
	Data T   `json:"data"`
}

func readModalCallback[T any](t *testing.T, s *discordtest.Server) modalCallback[T] {
	t.Helper()
	r, ok := s.Find(http.MethodPost, callbackPath)
	if !ok {
		t.Fatalf("O bot não respondeu à interação: %+v", s.Requests())
	}
	var c modalCallback[T]
	if err := json.Unmarshal([]byte(r.Body), &c); err != nil {
		t.Fatal(err)
	}
	return c
}

// openedModal devolve o formulário aberto pelo bot
func openedModal(t *testing.T, s *discordtest.Server) modal {
	t.Helper()
	c := readModalCallback[modal](t, s)
	if c.Type != 9 {
		t.Fatalf("Esperava um formulário, Encontrado: %+v", c)
	}
	return c.Data
}

type flaggedMessage struct {
	message
	Flags int `json:"flags"`
}

// callbackMessage devolve a mensagem com que o bot respondeu
func callbackMessage(t *testing.T, s *discordtest.Server) modalCallback[flaggedMessage] {
	t.Helper()
	return readModalCallback[flaggedMessage](t, s)
}

// checkRefused verifica que o bot só respondeu que falta o cargo
func checkRefused(t *testing.T, s *discordtest.Server) {
	t.Helper()
	checkRequests(t, s, "POST "+callbackPath)
	if m := callbackMessage(t, s); m.Data.Flags != 64 || m.Data.Content != "Acesso restrito aos cargos autorizados." {
		t.Fatalf("Resposta incorreta: %+v", m)
	}
}

func textField(id, value string) string {
	return fmt.Sprintf(`{"type": 4, "id": 9, "custom_id": %q, "value": %q}`, id, value)
}

func interactionPayload(interactionType int, role, extra string) string {
	return fmt.Sprintf(`{
		"id": "600000000000000000", "application_id": %q, "type": %d, "token": "token", "version": 1,
		"guild_id": %q, "channel_id": %q, "channel": {"id": %q, "type": 0},
		"member": {"user": {"id": %q, "username": "moderador"}, "roles": [%q], "permissions": "0"}, %s
	}`, testAppID, interactionType, testGuildID, testChannelID, testChannelID, testModID, role, extra)
}

// submitModal submete um formulário com estes campos, por alguém com este cargo
func submitModal(t *testing.T, s *discordtest.Server, cfg *config.Config, role, customID string, fields ...string) {
	t.Helper()
	handler, arg, ok := commands.FindModal(customID)
	if !ok {
		t.Fatalf("O formulário %q não está registado.", customID)
	}
	labels := make([]string, len(fields))
	for i, field := range fields {
		labels[i] = fmt.Sprintf(`{"type": 18, "id": %d, "component": %s}`, i+1, field)
	}
	data := fmt.Sprintf(`"data": {"custom_id": %q, "components": [%s]}`, customID, strings.Join(labels, ","))
	handler(s.Modal(t, interactionPayload(5, role, data)), cfg, arg)
}

// pressButton carrega num botão de uma mensagem com estes embeds, por alguém com este cargo
func pressButton(t *testing.T, s *discordtest.Server, cfg *config.Config, role, customID, embeds string) {
	t.Helper()
	handler, arg, ok := commands.FindComponent(customID)
	if !ok {
		t.Fatalf("O botão %q não está registado.", customID)
	}
	data := fmt.Sprintf(`"message": {"id": "3", "channel_id": %q, "author": {"id": "2", "username": "bot"}, "embeds": %s},
		"data": {"component_type": 2, "custom_id": %q}`, testChannelID, embeds, customID)
	handler(s.Component(t, interactionPayload(3, role, data)), cfg, arg)
}
