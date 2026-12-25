package tests

import (
	"NEEI-DiscordBot/internal/commands"
	"NEEI-DiscordBot/internal/config"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/bwmarrin/discordgo"
)

func TestCommandBan(t *testing.T) {
	mockConfig := &config.Config{
		RoleDev:         "roledev",
		RoleDirecao:     "roledirecao",
		RoleNEEI:        "roleneei",
		RolePresiApe:    "rolepresiape",
		RolePresiDeptec: "rolepresideptec",
	}

	// Buscamos o comando
	var commandFound commands.BotCommand
	found := false

	// Iteramos sobre os comandos
	for _, cmdConfig := range commands.ComandosLista {
		cmd := cmdConfig(mockConfig)
		if cmd.Definition.Name == "ban" {
			commandFound = cmd
			found = true
			break
		}
	}

	// Verifica se o comando foi encontrado
	if !found {
		t.Fatal("O comando 'ban' não foi encontrado.")
	}

	// Verifica a Descrição
	expectedDesc := "Bane um membro"
	if commandFound.Definition.Description != expectedDesc {
		t.Fatalf("Descrição incorreta do comando 'ban'. Esperado: %s, Encontrado: %s ", expectedDesc, commandFound.Definition.Description)
	}

	// Verifica o numero de opções (2)
	if len(commandFound.Definition.Options) != 2 {
		t.Fatalf("Esperava duas opções no comando 'ban', mas encontrou %d", len(commandFound.Definition.Options))
	}

	// Verifica a opção
	opt1 := commandFound.Definition.Options[0]
	if opt1.Name != "membro" {
		t.Fatalf("Nome da opção incorreto. Esperado: 'membro', Encontrado: '%s'", opt1.Name)
	}

	// Verifica o tipo de opções
	if opt1.Type != discordgo.ApplicationCommandOptionUser {
		t.Fatalf("Tipo de opção incorreto. Esperado: User, Encontrado %d", opt1.Type)
	}

	// Verifica a obrigatoriedade
	if !opt1.Required {
		t.Fatalf("A opção 'membro' deve ser obrigatória. Esperado: true, Encontrado: %t", opt1.Required)
	}

	opt2 := commandFound.Definition.Options[1]
	if opt2.Name != "razao" {
		t.Fatalf("Nome da opção incorreto. Esperado: 'razão', Encontrado: '%s'", opt2.Name)
	}

	// Verifica o tipo de opções
	if opt2.Type != discordgo.ApplicationCommandOptionString {
		t.Fatalf("Tipo de opção incorreto. Esperado: String, Encontrado %d", opt2.Type)
	}

	// Verifica a obrigatoriedade
	if !opt2.Required {
		t.Fatalf("A opção 'razão' deve ser obrigatória. Esperado: true, Encontrado: %t", opt2.Required)
	}

	// Verifica se o Handler existe
	if commandFound.Handler == nil {
		t.Fatal("O Handler do comando é nulo.")
	}

	// Verifica as roles requeridas
	expectedRole := []string{"roledev", "roledirecao", "rolepresiape", "rolepresideptec"}

	// Verifica o numero de roles
	if len(commandFound.RequiredRoles) != len(expectedRole) {
		t.Fatalf("Número de roles incorretos. Esperado: %d, Encontrado: %d", len(expectedRole), len(commandFound.RequiredRoles))
	}

	// Verifica se as roles corretas foram adicionadas
	for i, role := range commandFound.RequiredRoles {
		if role != expectedRole[i] {
			t.Fatalf("Role incorreta. Esperado: %s, Encontrado: %s", expectedRole[i], role)
		}
	}
}

// roundTripFunc permite intercetar os pedidos ao Discord sem usar a rede
type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// TestBanHandler verifica que o ban leva a razão e não pede para apagar mensagens
func TestBanHandler(t *testing.T) {
	var handler func(*discordgo.Session, *discordgo.InteractionCreate)
	for _, cmdConfig := range commands.ComandosLista {
		if cmd := cmdConfig(&config.Config{}); cmd.Definition.Name == "ban" {
			handler = cmd.Handler
		}
	}
	if handler == nil {
		t.Fatal("O comando 'ban' não foi encontrado.")
	}

	s, err := discordgo.New("Bot teste")
	if err != nil {
		t.Fatal(err)
	}

	bans, query, reason, reply := 0, "", "", ""
	s.Client = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		status, body := http.StatusOK, "{}"
		switch {
		case r.Method == http.MethodPut && strings.HasSuffix(r.URL.Path, "/guilds/guild/bans/alvo"):
			bans++
			query = r.URL.RawQuery
			reason = r.Header.Get("X-Audit-Log-Reason")
			status, body = http.StatusNoContent, ""
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/users/alvo"):
			body = `{"id":"alvo"}`
		case r.Method == http.MethodPatch:
			data, err := io.ReadAll(r.Body)
			if err != nil {
				return nil, err
			}
			reply = string(data)
		default:
			t.Errorf("Pedido inesperado: %s %s", r.Method, r.URL.Path)
		}
		return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})}

	handler(s, &discordgo.InteractionCreate{Interaction: &discordgo.Interaction{
		Type:    discordgo.InteractionApplicationCommand,
		GuildID: "guild",
		Member:  &discordgo.Member{User: &discordgo.User{ID: "moderador"}},
		Data: discordgo.ApplicationCommandInteractionData{
			Options: []*discordgo.ApplicationCommandInteractionDataOption{
				{Name: "membro", Type: discordgo.ApplicationCommandOptionUser, Value: "alvo"},
				{Name: "razao", Type: discordgo.ApplicationCommandOptionString, Value: "spam não"},
			},
		},
	}})

	if bans != 1 || query != "" {
		t.Errorf("Esperado um ban sem parâmetros no URL, encontrado: %d bans, %q", bans, query)
	}
	if want := "spam%20n%C3%A3o"; reason != want {
		t.Errorf("Razão incorreta. Esperado: %q, Encontrado: %q", want, reason)
	}
	if !strings.Contains(reply, "Membro foi banido com sucesso.") {
		t.Errorf("Resposta incorreta: %q", reply)
	}
}
