package tests

import (
	"NEEI-DiscordBot/internal/commands"
	"NEEI-DiscordBot/internal/config"
	"NEEI-DiscordBot/internal/discordtest"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/disgoorg/disgo/discord"
)

// linksCallbackPath é onde o bot dá a primeira resposta às interações de teste
const linksCallbackPath = "/interactions/600000000000000000/token/callback"

// linksPayload cria o JSON de uma interação do moderador de teste
func linksPayload(t *testing.T, interactionType int, role string, data map[string]any) string {
	t.Helper()
	type object = map[string]any
	payload, err := json.Marshal(object{
		"id": "600000000000000000", "application_id": testAppID, "type": interactionType, "token": "token", "version": 1,
		"guild_id":   testGuildID,
		"channel_id": testChannelID,
		"channel":    object{"id": testChannelID, "type": 0},
		"member":     object{"user": object{"id": testModID, "username": "moderador"}, "roles": []string{role}, "permissions": "0"},
		"message":    object{"id": "3", "channel_id": testChannelID, "author": object{"id": testAppID, "username": "bot"}},
		"data":       data,
	})
	if err != nil {
		t.Fatal(err)
	}
	return string(payload)
}

// chooseSection escolhe uma secção no menu do /links
func chooseSection(t *testing.T, s *discordtest.Server, cfg *config.Config, key string) {
	t.Helper()
	handler, arg, ok := commands.FindComponent("links")
	if !ok {
		t.Fatal("O menu dos links não tem handler.")
	}
	handler(s.Component(t, linksPayload(t, 3, roleMember, map[string]any{
		"component_type": 3, "custom_id": "links", "values": []string{key},
	})), cfg, arg)
}

// linksHash é o resumo dos links que vai no CustomID do formulário
func linksHash(links string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(links)))[:16]
}

// submitLinksForm submete o formulário do /editar-links, aberto quando a secção tinha os links original
func submitLinksForm(t *testing.T, s *discordtest.Server, cfg *config.Config, role, key, original, text string) {
	t.Helper()
	customID := "editar-links:" + key + ":" + linksHash(original)
	handler, arg, ok := commands.FindModal(customID)
	if !ok || arg != key+":"+linksHash(original) || len(customID) > 100 {
		t.Fatalf("O formulário dos links não tem handler, ou o argumento está errado: %q", arg)
	}
	handler(s.Modal(t, linksPayload(t, 5, role, map[string]any{
		"custom_id": customID,
		"components": []any{map[string]any{"type": 18, "id": 1, "component": map[string]any{
			"type": 4, "id": 2, "custom_id": "links", "value": text,
		}}},
	})), cfg, arg)
}

// linksMenu contém os campos verificados do menu do /links
type linksMenu struct {
	Type     discord.ComponentType            `json:"type"`
	CustomID string                           `json:"custom_id"`
	Options  []discord.StringSelectMenuOption `json:"options"`
}

// readMenu lê o menu da resposta, que tem de ser o único componente
func readMenu(t *testing.T, s *discordtest.Server) linksMenu {
	t.Helper()
	r, _ := s.Find(http.MethodPatch, replyPath)
	var m struct {
		Components []struct {
			Components []linksMenu `json:"components"`
		} `json:"components"`
	}
	if err := json.Unmarshal([]byte(r.Body), &m); err != nil {
		t.Fatalf("Resposta inválida: %v", err)
	}
	if len(m.Components) != 1 || len(m.Components[0].Components) != 1 {
		t.Fatalf("Esperava uma linha só com o menu, Encontrado: %+v", m)
	}
	return m.Components[0].Components[0]
}

// checkLinksMenu verifica as secções do menu, por ordem, e qual está escolhida
func checkLinksMenu(t *testing.T, menu linksMenu, current string, keys ...string) {
	t.Helper()
	if menu.Type != discord.ComponentTypeStringSelectMenu || menu.CustomID != "links" {
		t.Errorf("Menu incorreto: %+v", menu)
	}
	var got, selected []string
	for _, option := range menu.Options {
		got = append(got, option.Value)
		if option.Default {
			selected = append(selected, option.Value)
		}
		if section, _ := commands.FindSection(option.Value); option.Label != section.Title {
			t.Errorf("Título incorreto no menu: %+v", option)
		}
	}
	if !slices.Equal(got, keys) || !slices.Equal(selected, []string{current}) {
		t.Errorf("Menu incorreto. Esperado: %q com %q escolhida, Encontrado: %q com %q", keys, current, got, selected)
	}
}

// checkSectionChoices verifica que as choices são as secções, por ordem
func checkSectionChoices(t *testing.T, opt discord.ApplicationCommandOptionString) {
	t.Helper()
	if len(opt.Choices) != len(commands.Sections) {
		t.Fatalf("Devia ter %d choices, mas tem: %d", len(commands.Sections), len(opt.Choices))
	}
	for i, section := range commands.Sections {
		if choice := opt.Choices[i]; choice.Name != section.Title || choice.Value != section.Key {
			t.Errorf("Choice incorreta. Esperado: %s, Encontrado: %+v", section.Key, choice)
		}
	}
}

// callback contém os campos verificados da primeira resposta a uma interação
type callback struct {
	Type int `json:"type"`
	Data struct {
		Content    string `json:"content"`
		Flags      int    `json:"flags"`
		CustomID   string `json:"custom_id"`
		Title      string `json:"title"`
		Components []struct {
			Label       string `json:"label"`
			Description string `json:"description"`
			Component   struct {
				CustomID    string `json:"custom_id"`
				Style       int    `json:"style"`
				Value       string `json:"value"`
				Placeholder string `json:"placeholder"`
				Required    bool   `json:"required"`
				MaxLength   int    `json:"max_length"`
			} `json:"component"`
		} `json:"components"`
	} `json:"data"`
}

// readCallback lê a primeira resposta a uma interação
func readCallback(t *testing.T, s *discordtest.Server) callback {
	t.Helper()
	r, ok := s.Find(http.MethodPost, linksCallbackPath)
	if !ok {
		t.Fatal("A interação não teve resposta.")
	}
	var c callback
	if err := json.Unmarshal([]byte(r.Body), &c); err != nil {
		t.Fatalf("Resposta inválida: %v (%s)", err, r.Body)
	}
	return c
}

// checkReply verifica a cor e uma parte do texto da resposta
func checkReply(t *testing.T, s *discordtest.Server, color int, want ...string) {
	t.Helper()
	m := reply(t, s)
	if len(m.Embeds) != 1 || m.Embeds[0].Color != color {
		t.Fatalf("Esperava um embed com a cor %x, Encontrado: %+v", color, m)
	}
	for _, part := range want {
		if !strings.Contains(m.text(), part) {
			t.Errorf("Resposta incorreta. Esperado: %q, Encontrado: %q", part, m.text())
		}
	}
	if length := len([]rune(m.text())); length > 4096 {
		t.Errorf("A resposta não cabe num embed: %d caracteres", length)
	}
}
