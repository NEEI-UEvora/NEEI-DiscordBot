package tests

import (
	"NEEI-DiscordBot/internal/commands"
	"NEEI-DiscordBot/internal/discordtest"
	"net/http"
	"testing"
)

// moderationCommands são os comandos que castigam um membro e o pedido que cada um faz ao Discord
var moderationCommands = []struct {
	name, method, path string
	options            []option
}{
	{"kick", http.MethodDelete, memberPath, []option{stringOption("razao", "spam")}},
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
				punish(t, s, tt.people, cmd.name, append([]option{userOption("membro", testTargetID)}, cmd.options...)...)

				if _, done := s.Find(cmd.method, cmd.path); done != tt.allowed {
					t.Errorf("Castigo aplicado: %t, Esperado: %t", done, tt.allowed)
				}
				if content := lastReply(t, s).text(); (content == refused) == tt.allowed {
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
			punish(t, s, left, cmd.name, append([]option{userOption("membro", testTargetID)}, cmd.options...)...)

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
			punish(t, s, defaultPeople, cmd.name, options...)

			const want = "O bot não tem permissão para isto. O cargo dele tem de estar acima dos cargos do membro."
			if content := lastReply(t, s).text(); content != want {
				t.Errorf("Resposta incorreta. Esperado: %q, Encontrado: %q", want, content)
			}
		})

		t.Run(cmd.name+" cargos desconhecidos", func(t *testing.T) {
			s := discordtest.New(t)
			unknownRoles := defaultPeople
			unknownRoles.guildStatus = http.StatusForbidden
			punish(t, s, unknownRoles, cmd.name, options...)

			if _, done := s.Find(cmd.method, cmd.path); done {
				t.Error("O castigo não devia ter sido aplicado.")
			}
		})
	}
}

// TestModerationBotRank verifica que o membro só é avisado se o bot o puder castigar
func TestModerationBotRank(t *testing.T) {
	const forbidden = "O bot não tem permissão para isto. O cargo dele tem de estar acima dos cargos do membro."

	for _, cmd := range moderationCommands {
		options := append([]option{userOption("membro", testTargetID)}, cmd.options...)

		for name, target := range map[string]string{"igual": roleSupport, "abaixo": roleBoard} {
			t.Run(cmd.name+" "+name, func(t *testing.T) {
				s := discordtest.New(t)
				respondNotice(s)
				punish(t, s, people{modRole: roleBot, targetRole: target, permissions: "0", owner: "999", botRole: roleSupport}, cmd.name, options...)

				if content := lastReply(t, s).text(); content != forbidden {
					t.Errorf("Resposta incorreta: %q", content)
				}
				for _, r := range s.Requests() {
					if r.Path == dmPath || r.Method == cmd.method && r.Path == cmd.path {
						t.Errorf("Pedido inesperado: %s %s", r.Method, r.Path)
					}
				}
			})
		}

		t.Run(cmd.name+" bot desconhecido", func(t *testing.T) {
			s := discordtest.New(t)
			// O runCommandAs define o bot, por isso trocamos a resposta quando o servidor é lido
			s.After(http.MethodGet, guildPath, func() { s.Respond(http.MethodGet, botPath, http.StatusInternalServerError, "{}") })
			punish(t, s, defaultPeople, cmd.name, options...)
			if _, done := s.Find(cmd.method, cmd.path); !done {
				t.Error("Sem saber o cargo do bot, a decisão devia ser do Discord.")
			}
		})
	}
}

// TestBanConfirmResponseFails verifica que quem confirma sabe que o membro não foi banido
func TestBanConfirmResponseFails(t *testing.T) {
	s := discordtest.New(t)
	askBan(t, s)
	s.Respond(http.MethodPost, clickPath, http.StatusInternalServerError, "{}")
	click(t, s, moderationConfig(), "ban_confirmar:"+banID)

	checkBanned(t, s, false)
	checkLastReply(t, s, commands.ColorError, "O membro não foi banido, usa /ban novamente.")
}
