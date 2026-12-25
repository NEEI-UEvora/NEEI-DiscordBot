package tests

import (
	"NEEI-DiscordBot/internal/commands"
	"NEEI-DiscordBot/internal/config"
	"NEEI-DiscordBot/internal/discordtest"
	"net/http"
	"strings"
	"testing"

	"github.com/disgoorg/disgo/discord"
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

	// Verifica o numero de opções (3)
	if len(commandFound.Definition.Options) != 3 {
		t.Fatalf("Esperava três opções no comando 'ban', mas encontrou %d", len(commandFound.Definition.Options))
	}

	// Verifica a opção
	opt1, ok := commandFound.Definition.Options[0].(discord.ApplicationCommandOptionUser)
	if !ok {
		t.Fatalf("Tipo de opção incorreto. Esperado: User, Encontrado %T", commandFound.Definition.Options[0])
	}
	if opt1.Name != "membro" {
		t.Fatalf("Nome da opção incorreto. Esperado: 'membro', Encontrado: '%s'", opt1.Name)
	}

	// Verifica a obrigatoriedade
	if !opt1.Required {
		t.Fatalf("A opção 'membro' deve ser obrigatória. Esperado: true, Encontrado: %t", opt1.Required)
	}

	opt2, ok := commandFound.Definition.Options[1].(discord.ApplicationCommandOptionString)
	if !ok {
		t.Fatalf("Tipo de opção incorreto. Esperado: String, Encontrado %T", commandFound.Definition.Options[1])
	}
	if opt2.Name != "razao" {
		t.Fatalf("Nome da opção incorreto. Esperado: 'razão', Encontrado: '%s'", opt2.Name)
	}

	// Verifica a obrigatoriedade
	if !opt2.Required {
		t.Fatalf("A opção 'razão' deve ser obrigatória. Esperado: true, Encontrado: %t", opt2.Required)
	}

	checkReasonOption(t, opt2, true)

	opt3, ok := commandFound.Definition.Options[2].(discord.ApplicationCommandOptionString)
	if !ok || opt3.Name != "apagar" || opt3.Required {
		t.Fatalf("A opção 'apagar' deve ser uma String opcional, encontrado: %+v", commandFound.Definition.Options[2])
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

// TestBanHandler verifica a razão, o tempo de mensagens a apagar e a resposta
func TestBanHandler(t *testing.T) {
	const success = "**alvo** foi banido com sucesso."
	const invalid = "O membro não foi banido."

	tests := []struct {
		apagar   string // vazio: argumento não preenchido
		wantBody string // vazio: não deve banir
		wantMsg  string
	}{
		{"", `{}`, success},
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
			s := discordtest.New(t)
			s.Respond(http.MethodPut, banPath, http.StatusNoContent, "")

			options := []option{userOption("membro", testTargetID), stringOption("razao", "spam não")}
			if tt.apagar != "" {
				options = append(options, stringOption("apagar", tt.apagar))
			}
			punish(t, s, defaultPeople, "ban", options...)

			if tt.wantBody == "" {
				checkRequests(t, s, "PATCH "+replyPath)
			} else {
				checkOrder(t, s, "GET "+guildPath, "PATCH "+replyPath, "PUT "+banPath, "PATCH "+replyPath)

				ban, _ := s.Find(http.MethodPut, banPath)
				if ban.Body != tt.wantBody {
					t.Errorf("Pedido de ban incorreto. Esperado: %q, Encontrado: %q", tt.wantBody, ban.Body)
				}
				checkReason(t, s, http.MethodPut, banPath, "@moderador: spam não")
			}

			content := lastReply(t, s).text()
			if !strings.Contains(content, tt.wantMsg) {
				t.Errorf("Resposta incorreta. Esperado: %q, Encontrado: %q", tt.wantMsg, content)
			}
			if deleted := strings.Contains(content, "foram apagadas"); deleted != (tt.wantBody != "" && tt.apagar != "") {
				t.Errorf("A resposta não corresponde às mensagens apagadas: %q", content)
			}
		})
	}
}

// TestBanRefused verifica os pedidos recusados antes da confirmação
func TestBanRefused(t *testing.T) {
	for _, tt := range []struct{ name, membro, razao, want string }{
		{"próprio", testModID, "spam", "Não te podes banir a ti próprio."},
		{"sem razão", testTargetID, "  ", "Não podes banir um membro sem razão."},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := discordtest.New(t)
			runCommand(t, s, moderationConfig(), "ban", userOption("membro", tt.membro), stringOption("razao", tt.razao))
			checkRequests(t, s, "PATCH "+replyPath)
			checkReply(t, s, commands.ColorWarning, tt.want)
		})
	}
}
