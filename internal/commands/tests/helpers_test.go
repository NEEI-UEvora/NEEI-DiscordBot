package tests

import (
	"NEEI-DiscordBot/internal/commands"
	"NEEI-DiscordBot/internal/config"
	"NEEI-DiscordBot/internal/discordtest"
	"cmp"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"testing"

	"github.com/disgoorg/disgo/discord"
)

// IDs usados nos eventos de teste
const (
	testAppID     = "100000000000000000"
	testGuildID   = "200000000000000000"
	testChannelID = "300000000000000000"
	testLinksID   = "310000000000000000"
	testDestID    = "320000000000000000"
	testModID     = "400000000000000000"
	testTargetID  = "500000000000000000"
)

// Paths da API usados pelos comandos
const (
	replyPath  = "/webhooks/" + testAppID + "/token/messages/@original"
	memberPath = "/guilds/" + testGuildID + "/members/" + testTargetID
	banPath    = "/guilds/" + testGuildID + "/bans/" + testTargetID
	guildPath  = "/guilds/" + testGuildID
	botPath    = guildPath + "/members/" + testAppID
)

// Cargos do servidor de teste, do mais baixo para o mais alto
const (
	roleMember  = "901"
	roleSupport = "902"
	roleBoard   = "903"
	roleBot     = "904"
)

// people descreve quem usa um comando e quem o sofre
type people struct {
	modRole, targetRole string
	permissions         string // permissões do moderador no canal
	owner               string // dono do servidor
	targetLeft          bool   // o alvo já não está no servidor
	botRole             string // cargo do bot, roleBot por omissão
	guildStatus         int    // resposta do Discord ao pedido dos cargos, 200 por omissão
}

// defaultPeople é um moderador acima do alvo
var defaultPeople = people{modRole: roleSupport, targetRole: roleMember, permissions: "0", owner: "999"}

// option é uma opção preenchida num comando
type option struct {
	Name  string                               `json:"name"`
	Type  discord.ApplicationCommandOptionType `json:"type"`
	Value any                                  `json:"value"`
}

func userOption(name, id string) option {
	return option{name, discord.ApplicationCommandOptionTypeUser, id}
}

func stringOption(name, value string) option {
	return option{name, discord.ApplicationCommandOptionTypeString, value}
}

func intOption(name string, value int) option {
	return option{name, discord.ApplicationCommandOptionTypeInt, value}
}

func channelOption(name, id string) option {
	return option{name, discord.ApplicationCommandOptionTypeChannel, id}
}

// respondBot define o cargo do bot no servidor
func respondBot(s *discordtest.Server, role string) {
	s.Respond(http.MethodGet, botPath, http.StatusOK, fmt.Sprintf(`{"user": {"id": %q, "username": "bot"}, "roles": [%q]}`, testAppID, role))
}

// runCommand executa o handler de um comando, invocado pelo moderador de teste
func runCommand(t *testing.T, s *discordtest.Server, cfg *config.Config, name string, options ...option) {
	t.Helper()
	runCommandAs(t, s, cfg, defaultPeople, name, options...)
}

// runCommandAs é o runCommand com os cargos e as permissões à escolha
func runCommandAs(t *testing.T, s *discordtest.Server, cfg *config.Config, p people, name string, options ...option) {
	t.Helper()

	s.Respond(http.MethodGet, guildPath, cmp.Or(p.guildStatus, http.StatusOK), fmt.Sprintf(`{"id": %q, "owner_id": %q, "roles": [
		{"id": %q, "position": 1, "permissions": "0"},
		{"id": %q, "position": 2, "permissions": "0"},
		{"id": %q, "position": 3, "permissions": "0"},
		{"id": %q, "position": 4, "permissions": "0"}
	]}`, testGuildID, p.owner, roleMember, roleSupport, roleBoard, roleBot))
	respondBot(s, cmp.Or(p.botRole, roleBot))

	type object = map[string]any
	members := object{testModID: object{"roles": []string{p.modRole}, "permissions": p.permissions}}
	if !p.targetLeft {
		members[testTargetID] = object{"roles": []string{p.targetRole}, "permissions": "0"}
	}
	payload, err := json.Marshal(object{
		"id": "600000000000000000", "application_id": testAppID, "type": 2, "token": "token", "version": 1,
		"guild_id":   testGuildID,
		"channel_id": testChannelID,
		"channel":    object{"id": testChannelID, "type": 0},
		"member":     object{"user": object{"id": testModID, "username": "moderador"}, "roles": []string{p.modRole}, "permissions": p.permissions},
		"data": object{
			"id": "700000000000000000", "name": name, "type": 1, "options": options,
			"resolved": object{"users": object{
				testModID:    object{"id": testModID, "username": "moderador"},
				testTargetID: object{"id": testTargetID, "username": "alvo"},
			}, "members": members},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, cmdConfig := range commands.ComandosLista {
		if cmd := cmdConfig(cfg); cmd.Definition.Name == name {
			cmd.Handler(s.SlashCommand(t, string(payload)))
			return
		}
	}
	t.Fatalf("O comando '%s' não foi encontrado.", name)
}

// checkRequests verifica se o bot fez exatamente estes pedidos ("MÉTODO path"), por ordem
func checkRequests(t *testing.T, s *discordtest.Server, want ...string) {
	t.Helper()
	var got []string
	for _, r := range s.Requests() {
		got = append(got, r.Method+" "+r.Path)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("Pedidos incorretos. Esperado: %q, Encontrado: %q", want, got)
	}
}

// message contém os campos verificados das mensagens que o bot envia
type message struct {
	Content    string          `json:"content"`
	Embeds     []discord.Embed `json:"embeds"`
	Components []struct {
		Components []struct {
			Type     discord.ComponentType `json:"type"`
			Label    string                `json:"label"`
			CustomID string                `json:"custom_id"`
			Disabled bool                  `json:"disabled"`
		} `json:"components"`
	} `json:"components"`
}

// sentMessage lê a mensagem enviada num pedido, que tem de existir
func sentMessage(t *testing.T, s *discordtest.Server, method, path string) message {
	t.Helper()
	r, ok := s.Find(method, path)
	if !ok {
		t.Fatalf("O pedido %s %s não foi feito.", method, path)
	}
	var m message
	if err := json.Unmarshal([]byte(r.Body), &m); err != nil {
		t.Fatalf("Mensagem inválida: %v (%s)", err, r.Body)
	}
	return m
}

// reply lê a resposta dada a quem usou o comando
func reply(t *testing.T, s *discordtest.Server) message {
	t.Helper()
	return sentMessage(t, s, http.MethodPatch, replyPath)
}

// respondLinks define as mensagens existentes no canal de links, da mais recente para a mais antiga
func respondLinks(t *testing.T, s *discordtest.Server, contents ...string) {
	t.Helper()
	messages := []map[string]any{}
	for _, content := range contents {
		messages = append(messages, map[string]any{"id": "800000000000000000", "channel_id": testLinksID, "content": content})
	}
	body, err := json.Marshal(messages)
	if err != nil {
		t.Fatal(err)
	}
	s.Respond(http.MethodGet, "/channels/"+testLinksID+"/messages", http.StatusOK, string(body))
}

// text devolve o texto de uma mensagem, esteja no conteúdo ou no primeiro embed
func (m message) text() string {
	if m.Content == "" && len(m.Embeds) > 0 {
		return m.Embeds[0].Description
	}
	return m.Content
}
