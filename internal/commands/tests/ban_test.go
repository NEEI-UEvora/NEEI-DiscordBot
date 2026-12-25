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
	if len(commandFound.Definition.Options) != 3 {
		t.Fatalf("Esperava três opções no comando 'ban', mas encontrou %d", len(commandFound.Definition.Options))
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

	opt3 := commandFound.Definition.Options[2]
	if opt3.Name != "apagar" || opt3.Type != discordgo.ApplicationCommandOptionString || opt3.Required {
		t.Fatalf("A opção 'apagar' deve ser uma String opcional, encontrado: %+v", opt3)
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

// TestBanHandler verifica a razão, o tempo de mensagens a apagar e a resposta
func TestBanHandler(t *testing.T) {
	const success = "Membro foi banido com sucesso."
	const invalid = "O membro não foi banido."

	var handler func(*discordgo.Session, *discordgo.InteractionCreate)
	for _, cmdConfig := range commands.ComandosLista {
		if cmd := cmdConfig(&config.Config{}); cmd.Definition.Name == "ban" {
			handler = cmd.Handler
		}
	}
	if handler == nil {
		t.Fatal("O comando 'ban' não foi encontrado.")
	}

	tests := []struct {
		apagar   string // vazio: argumento não preenchido
		wantBody string // vazio: não deve banir
		wantMsg  string
	}{
		{"", `{"delete_message_seconds":0}`, success},
		{"30m", `{"delete_message_seconds":1800}`, success},
		{"24h", `{"delete_message_seconds":86400}`, success},
		{"7d", `{"delete_message_seconds":604800}`, success},
		{"168h", `{"delete_message_seconds":604800}`, success},
		{"8d", "", invalid},
		{"168h1s", "", invalid},
		{"0d", "", invalid},
		{"-1h", "", invalid},
		{"500ms", "", invalid},
		{"d", "", invalid},
		{"10", "", invalid},
		{"ontem", "", invalid},
	}

	for _, tt := range tests {
		t.Run("apagar="+tt.apagar, func(t *testing.T) {
			s, err := discordgo.New("Bot teste")
			if err != nil {
				t.Fatal(err)
			}

			banBody, reason, reply := "", "", ""
			s.Client = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				data := []byte{}
				if r.Body != nil {
					var err error
					if data, err = io.ReadAll(r.Body); err != nil {
						return nil, err
					}
				}

				status, body := http.StatusOK, "{}"
				switch {
				case r.Method == http.MethodPut && strings.HasSuffix(r.URL.Path, "/guilds/guild/bans/alvo"):
					banBody = string(data)
					reason = r.Header.Get("X-Audit-Log-Reason")
					status, body = http.StatusNoContent, ""
				case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/users/alvo"):
					body = `{"id":"alvo"}`
				case r.Method == http.MethodPatch:
					reply = string(data)
				default:
					t.Errorf("Pedido inesperado: %s %s", r.Method, r.URL.Path)
				}
				return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
			})}

			options := []*discordgo.ApplicationCommandInteractionDataOption{
				{Name: "membro", Type: discordgo.ApplicationCommandOptionUser, Value: "alvo"},
				{Name: "razao", Type: discordgo.ApplicationCommandOptionString, Value: "spam não"},
			}
			if tt.apagar != "" {
				options = append(options, &discordgo.ApplicationCommandInteractionDataOption{
					Name: "apagar", Type: discordgo.ApplicationCommandOptionString, Value: tt.apagar,
				})
			}

			handler(s, &discordgo.InteractionCreate{Interaction: &discordgo.Interaction{
				Type:    discordgo.InteractionApplicationCommand,
				GuildID: "guild",
				Member:  &discordgo.Member{User: &discordgo.User{ID: "moderador"}},
				Data:    discordgo.ApplicationCommandInteractionData{Options: options},
			}})

			if banBody != tt.wantBody {
				t.Errorf("Pedido de ban incorreto. Esperado: %q, Encontrado: %q", tt.wantBody, banBody)
			}
			if want := "spam%20n%C3%A3o"; tt.wantBody != "" && reason != want {
				t.Errorf("Razão incorreta. Esperado: %q, Encontrado: %q", want, reason)
			}
			if !strings.Contains(reply, tt.wantMsg) {
				t.Errorf("Resposta incorreta. Esperado: %q, Encontrado: %q", tt.wantMsg, reply)
			}
			if deleted := strings.Contains(reply, "foram apagadas"); deleted != (tt.wantBody != "" && tt.apagar != "") {
				t.Errorf("A resposta não corresponde às mensagens apagadas: %q", reply)
			}
		})
	}
}
