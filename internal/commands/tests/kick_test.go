package tests

import (
	"NEEI-DiscordBot/internal/commands"
	"NEEI-DiscordBot/internal/config"
	"NEEI-DiscordBot/internal/discordtest"
	"net/http"
	"testing"

	"github.com/disgoorg/disgo/discord"
)

func TestCommandKick(t *testing.T) {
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
		if cmd.Definition.Name == "kick" {
			commandFound = cmd
			found = true
			break
		}
	}

	// Verifica se o comando foi encontrado
	if !found {
		t.Fatal("O comando 'kick' não foi encontrado.")
	}

	// Verifica a Descrição
	expectedDesc := "Expulsa um user especifico"
	if commandFound.Definition.Description != expectedDesc {
		t.Fatalf("Descrição incorreta do comando 'kick'. Esperado: %s, Encontrado: %s ", expectedDesc, commandFound.Definition.Description)
	}

	// Verifica o numero de opções (2)
	if len(commandFound.Definition.Options) != 2 {
		t.Fatalf("Esperava duas opções no comando 'kick', mas encontrou %d", len(commandFound.Definition.Options))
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

	checkReasonOption(t, commandFound.Definition.Options[1], true)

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

// TestKickHandler verifica a expulsão e as recusas
func TestKickHandler(t *testing.T) {
	tests := []struct {
		name      string
		membro    string
		razao     string
		status    int // resposta do Discord à expulsão
		wantKick  bool
		wantColor int
		wantMsg   string
	}{
		{"sucesso", testTargetID, "spam", http.StatusNoContent, true, commands.ColorSuccess, "**alvo** foi expulso com sucesso."},
		{"recusado pelo Discord", testTargetID, "spam", http.StatusForbidden, true, commands.ColorError, "ERRO: Falha ao expulsar membro."},
		{"próprio", testModID, "spam", http.StatusNoContent, false, commands.ColorWarning, "Não te podes expulsar a ti próprio."},
		{"sem razão", testTargetID, "  ", http.StatusNoContent, false, commands.ColorWarning, "Não podes expulsar um membro sem razão."},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := discordtest.New(t)
			s.Respond(http.MethodDelete, memberPath, tt.status, "{}")

			runCommand(t, s, moderationConfig(), "kick", userOption("membro", tt.membro), stringOption("razao", tt.razao))

			if tt.wantKick {
				checkOrder(t, s, "GET "+guildPath, "DELETE "+memberPath, "PATCH "+replyPath)
			} else {
				checkRequests(t, s, "PATCH "+replyPath)
			}
			checkReply(t, s, tt.wantColor, tt.wantMsg)
		})
	}
}
