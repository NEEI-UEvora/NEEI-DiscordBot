package bot

import (
	"encoding/json"
	"fmt"
	"testing"

	"NEEI-DiscordBot/internal/config"
	"NEEI-DiscordBot/internal/discordtest"
)

const (
	serverID   = "10"
	channelID  = "20"
	categoryID = "30"
	userID     = "40"

	callbackPath = "/interactions/1/tok/callback"
	originalPath = "/webhooks/2/tok/messages/@original"
	channelsPath = "/guilds/" + serverID + "/channels"
)

// testConfig devolve uma config dummy com IDs válidos
func testConfig() *config.Config {
	return &config.Config{
		RoleDev:          "101",
		RoleDirecao:      "102",
		RolePresiApe:     "103",
		RoleVicePresiApe: "104",
		RoleNEEI:         "105",
		MuteChannelID:    "21",
		AutoMuteDuration: 10,
		LinksChannelID:   "22",
	}
}

// interaction constrói o JSON de uma interação feita por um membro do servidor
func interaction(interactionType int, data string) string {
	return fmt.Sprintf(`{
		"id": "1", "application_id": "2", "type": %d, "token": "tok", "version": 1,
		"guild_id": %q, "channel_id": %q, "channel": {"id": %q, "type": 0, "name": "tickets"},
		"member": {"user": {"id": %q, "username": "ana", "discriminator": "0"}, "roles": ["200"], "permissions": "0"},
		"message": {"id": "3", "channel_id": %q, "author": {"id": "2", "username": "bot"}},
		"data": %s
	}`, interactionType, serverID, channelID, channelID, userID, channelID, data)
}

func button(customID string) string {
	return interaction(3, fmt.Sprintf(`{"component_type": 2, "custom_id": %q}`, customID))
}

// component tem os campos dos componentes que os testes verificam
type component struct {
	Type       int         `json:"type"`
	Label      string      `json:"label"`
	CustomID   string      `json:"custom_id"`
	Disabled   bool        `json:"disabled"`
	Style      int         `json:"style"`
	Required   bool        `json:"required"`
	MinLength  int         `json:"min_length"`
	MaxLength  int         `json:"max_length"`
	Component  *component  `json:"component"`
	Components []component `json:"components"`
}

type message struct {
	Content string `json:"content"`
	Flags   int    `json:"flags"`
	Embeds  []struct {
		Title       string `json:"title"`
		Description string `json:"description"`
	} `json:"embeds"`
	Components []component `json:"components"`
}

type response struct {
	Type int `json:"type"`
	Data struct {
		message
		CustomID string `json:"custom_id"`
		Title    string `json:"title"`
	} `json:"data"`
}

// body devolve o corpo do pedido com este método e path, que tem de existir
func body[T any](t *testing.T, s *discordtest.Server, method, path string) T {
	t.Helper()
	r, ok := s.Find(method, path)
	if !ok {
		t.Fatalf("Esperava o pedido %s %s, mas os pedidos foram: %+v", method, path, s.Requests())
	}
	var v T
	if err := json.Unmarshal([]byte(r.Body), &v); err != nil {
		t.Fatalf("Corpo inválido em %s %s: %v", method, path, err)
	}
	return v
}

// expectEphemeral verifica que a única resposta foi uma mensagem ephemeral
func expectEphemeral(t *testing.T, s *discordtest.Server, content string) {
	t.Helper()
	if n := len(s.Requests()); n != 1 {
		t.Fatalf("Esperado 1 pedido, Encontrado: %+v", s.Requests())
	}
	res := body[response](t, s, "POST", callbackPath)
	if res.Type != 4 || res.Data.Flags != 64 || res.Data.Content != content {
		t.Fatalf("Esperava o ephemeral %q, Encontrado: %+v", content, res)
	}
}

// expectDeferred verifica que a primeira coisa que o bot fez foi confirmar a interação
func expectDeferred(t *testing.T, s *discordtest.Server, flags int) {
	t.Helper()
	res := body[response](t, s, "POST", callbackPath)
	if res.Type != 5 || res.Data.Flags != flags {
		t.Fatalf("Esperava uma resposta deferida com flags %d, Encontrado: %+v", flags, res)
	}
	if first := s.Requests()[0]; first.Path != callbackPath {
		t.Fatalf("A interação devia ser confirmada antes de tudo, mas o primeiro pedido foi: %+v", first)
	}
}

// text devolve o texto de uma mensagem, esteja no conteúdo ou no primeiro embed
func (m message) text() string {
	if m.Content == "" && len(m.Embeds) > 0 {
		return m.Embeds[0].Description
	}
	return m.Content
}
