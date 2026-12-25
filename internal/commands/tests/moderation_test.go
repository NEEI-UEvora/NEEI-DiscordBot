package tests

import (
	"NEEI-DiscordBot/internal/config"
	"NEEI-DiscordBot/internal/discordtest"
	"net/http"
	"testing"
)

// moderationCommands são os comandos que castigam um membro e o pedido que cada um faz ao Discord
var moderationCommands = []struct {
	name, method, path string
	options            []option
}{
	{"kick", http.MethodDelete, memberPath, nil},
	{"ban", http.MethodPut, banPath, []option{stringOption("razao", "spam")}},
	{"timeout", http.MethodPatch, memberPath, []option{stringOption("tempo", "1h")}},
}

// TestModerationRank verifica que ninguém castiga quem tem um cargo igual ou superior
func TestModerationRank(t *testing.T) {
	const refused = "Não podes fazer isto a um membro com um cargo igual ou superior ao teu."

	tests := []struct {
		name    string
		people  people
		allowed bool
	}{
		{"acima", people{modRole: roleSupport, targetRole: roleMember}, true},
		{"igual", people{modRole: roleSupport, targetRole: roleSupport}, false},
		{"abaixo", people{modRole: roleSupport, targetRole: roleBoard}, false},
		{"alvo é o dono", people{modRole: roleBoard, targetRole: roleMember, owner: testTargetID}, false},
		{"moderador é o dono", people{modRole: roleMember, targetRole: roleBoard, owner: testModID}, true},
	}

	for _, cmd := range moderationCommands {
		for _, tt := range tests {
			t.Run(cmd.name+" "+tt.name, func(t *testing.T) {
				if tt.people.owner == "" {
					tt.people.owner = "999"
				}
				tt.people.permissions = "0"
				s := discordtest.New(t)
				runCommandAs(t, s, &config.Config{}, tt.people, cmd.name, append([]option{userOption("membro", testTargetID)}, cmd.options...)...)

				if _, done := s.Find(cmd.method, cmd.path); done != tt.allowed {
					t.Errorf("Castigo aplicado: %t, Esperado: %t", done, tt.allowed)
				}
				if content := reply(t, s).Content; (content == refused) == tt.allowed {
					t.Errorf("Resposta incorreta: %q", content)
				}
			})
		}
	}
}

// TestModerationTargetLeft verifica que só o /ban funciona com quem já saiu do servidor
func TestModerationTargetLeft(t *testing.T) {
	left := defaultPeople
	left.targetLeft = true

	for _, cmd := range moderationCommands {
		t.Run(cmd.name, func(t *testing.T) {
			s := discordtest.New(t)
			runCommandAs(t, s, &config.Config{}, left, cmd.name, append([]option{userOption("membro", testTargetID)}, cmd.options...)...)

			if _, done := s.Find(cmd.method, cmd.path); done != (cmd.name == "ban") {
				t.Errorf("Castigo aplicado: %t", done)
			}
		})
	}
}

// TestModerationErrors verifica que a resposta explica o que falhou, e que nada acontece sem saber os cargos
func TestModerationErrors(t *testing.T) {
	for _, cmd := range moderationCommands {
		options := append([]option{userOption("membro", testTargetID)}, cmd.options...)

		t.Run(cmd.name+" bot sem permissão", func(t *testing.T) {
			s := discordtest.New(t)
			s.Respond(cmd.method, cmd.path, http.StatusForbidden, `{"code": 50013, "message": "Missing Permissions"}`)
			runCommand(t, s, &config.Config{}, cmd.name, options...)

			const want = "O bot não tem permissão para isto. O cargo dele tem de estar acima dos cargos do membro."
			if content := reply(t, s).Content; content != want {
				t.Errorf("Resposta incorreta. Esperado: %q, Encontrado: %q", want, content)
			}
		})

		t.Run(cmd.name+" cargos desconhecidos", func(t *testing.T) {
			s := discordtest.New(t)
			unknownRoles := defaultPeople
			unknownRoles.guildStatus = http.StatusForbidden
			runCommandAs(t, s, &config.Config{}, unknownRoles, cmd.name, options...)

			if _, done := s.Find(cmd.method, cmd.path); done {
				t.Error("O castigo não devia ter sido aplicado.")
			}
		})
	}
}
