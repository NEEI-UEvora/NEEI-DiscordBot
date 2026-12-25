package tests

import (
	"NEEI-DiscordBot/internal/commands"
	"NEEI-DiscordBot/internal/config"
	"NEEI-DiscordBot/internal/discordtest"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/disgoorg/disgo/discord"
)

func TestEchoCommand(t *testing.T) {
	// Criamos uma config dummy
	mockConfig := &config.Config{
		RoleDev:             "roledev",
		RoleDirecao:         "roledirecao",
		RoleNEEI:            "roleneei",
		RolePresiDeptec:     "rolepresideptec",
		RoleVicePresiDeptec: "rolevicepresideptec",
	}

	// Buscamos o comando
	var commandFound commands.BotCommand
	found := false

	// Iteramos sobre os comandos
	for _, cmdConfig := range commands.ComandosLista {
		cmd := cmdConfig(mockConfig)
		if cmd.Definition.Name == "echo" {
			commandFound = cmd
			found = true
			break
		}
	}

	// Verifica se o comando foi encontrado
	if !found {
		t.Fatal("O comando 'echo' não foi encontrado.")
	}

	// Verifica a Descrição
	expectedDesc := "Repete o que é inserido"
	if commandFound.Definition.Description != expectedDesc {
		t.Fatalf("Descrição incorreta do comando 'echo'. Esperado: %s, Encontrado: %s ", expectedDesc, commandFound.Definition.Description)
	}

	// Verifica o numero de opções
	if len(commandFound.Definition.Options) != 1 {
		t.Fatalf("Esperava uma opção no comando echo, mas encontrou %d", len(commandFound.Definition.Options))
	}

	// Verifica as opções
	opt, ok := commandFound.Definition.Options[0].(discord.ApplicationCommandOptionString)
	if !ok {
		t.Fatalf("Tipo de opção incorreto. Esperado: String, Encontrado %T", commandFound.Definition.Options[0])
	}
	if opt.Name != "texto" {
		t.Fatalf("Nome da opção incorreto. Esperado: 'texto', Encontrado: '%s'", opt.Name)
	}

	// Verifica a obrigatoriedade
	if !opt.Required {
		t.Fatalf("A opção 'texto' deve ser obrigatória. Esperado: true, Encontrado: %t", opt.Required)
	}

	// Verifica se o Handler existe
	if commandFound.Handler == nil {
		t.Fatal("O Handler do comando é nulo.")
	}

	// Verifica o cooldown
	if commandFound.Cooldown != 5*time.Second {
		t.Fatalf("O cooldown devia ser 5, mas é: %s ", commandFound.Cooldown)
	}

	// Verifica as roles requeridas
	expectedRole := []string{"roledev", "roledirecao", "rolepresideptec", "rolevicepresideptec"}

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

// TestEchoHandler verifica se o texto é enviado para o canal onde o comando foi usado
func TestEchoHandler(t *testing.T) {
	const channelPath = "/channels/" + testChannelID + "/messages"

	tests := []struct {
		name    string
		status  int // resposta do Discord à mensagem
		wantMsg string
	}{
		{"sucesso", http.StatusOK, "Mensagem enviada com sucesso."},
		{"recusado pelo Discord", http.StatusForbidden, "ERRO: Falha ao enviar mensagem."},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := discordtest.New(t)
			s.Respond(http.MethodPost, channelPath, tt.status, "{}")

			runCommand(t, s, &config.Config{}, "echo", stringOption("texto", "Olá a todos!"))
			checkRequests(t, s, "POST "+channelPath, "PATCH "+replyPath)

			if content := sentMessage(t, s, http.MethodPost, channelPath).Content; content != "Olá a todos!" {
				t.Errorf("Mensagem incorreta. Esperado: %q, Encontrado: %q", "Olá a todos!", content)
			}
			if content := reply(t, s).Content; content != tt.wantMsg {
				t.Errorf("Resposta incorreta. Esperado: %q, Encontrado: %q", tt.wantMsg, content)
			}
		})
	}
}

// TestEchoMentions verifica que só quem pode mencionar toda a gente o consegue fazer através do bot
func TestEchoMentions(t *testing.T) {
	const channelPath = "/channels/" + testChannelID + "/messages"

	tests := []struct {
		name        string
		permissions string
		want        []string // tipos de menções permitidos
	}{
		{"sem permissão", "2048", []string{"users"}},
		{"com permissão", "131072", []string{"users", "roles", "everyone"}},
		{"administrador", "8", []string{"users", "roles", "everyone"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := defaultPeople
			p.permissions = tt.permissions
			s := discordtest.New(t)
			runCommandAs(t, s, &config.Config{}, p, "echo", stringOption("texto", "@everyone olá"))

			r, _ := s.Find(http.MethodPost, channelPath)
			var body struct {
				AllowedMentions struct {
					Parse []string `json:"parse"`
				} `json:"allowed_mentions"`
			}
			if err := json.Unmarshal([]byte(r.Body), &body); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(body.AllowedMentions.Parse, tt.want) {
				t.Errorf("Menções incorretas. Esperado: %s, Encontrado: %s", tt.want, body.AllowedMentions.Parse)
			}
		})
	}
}

// TestEchoMentionableRole verifica que quem não pode mencionar tudo só menciona os cargos mencionáveis
func TestEchoMentionableRole(t *testing.T) {
	s := discordtest.New(t)
	s.Respond(http.MethodGet, guildPath+"/roles", http.StatusOK, `[
		{"id": "71", "mentionable": true, "permissions": "0"},
		{"id": "72", "mentionable": false, "permissions": "0"},
		{"id": "73", "mentionable": true, "permissions": "0"}
	]`)
	runCommand(t, s, &config.Config{}, "echo", stringOption("texto", "<@&71> <@&72> olá"))

	r, _ := s.Find(http.MethodPost, "/channels/"+testChannelID+"/messages")
	if !strings.Contains(r.Body, `"roles":["71"]`) {
		t.Errorf("Só o cargo 71 devia ser mencionado: %s", r.Body)
	}
}
