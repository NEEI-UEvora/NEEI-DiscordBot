package tests

import (
	"NEEI-DiscordBot/internal/commands"
	"NEEI-DiscordBot/internal/discordtest"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
)

// findCommand devolve um comando criado com a config de moderação
func findCommand(t *testing.T, name string) commands.BotCommand {
	t.Helper()
	for _, cmdConfig := range commands.ComandosLista {
		if cmd := cmdConfig(moderationConfig()); cmd.Definition.Name == name {
			return cmd
		}
	}
	t.Fatalf("O comando '%s' não foi encontrado.", name)
	return commands.BotCommand{}
}

// removeTimeout executa o /retirar-timeout num alvo com este cargo e fim de timeout
func removeTimeout(t *testing.T, s *discordtest.Server, targetRole string, until time.Time, reason string) {
	t.Helper()
	respondNotice(s)
	s.Respond(http.MethodGet, guildPath, http.StatusOK, fmt.Sprintf(`{"id": %q, "owner_id": "999", "roles": [
		{"id": %q, "position": 1}, {"id": %q, "position": 2}, {"id": %q, "position": 3}, {"id": %q, "position": 4}
	]}`, testGuildID, roleMember, roleSupport, roleBoard, roleBot))
	respondBot(s, roleBot)

	type object = map[string]any
	options := []option{userOption("membro", testTargetID)}
	if reason != "" {
		options = append(options, stringOption("razao", reason))
	}
	target := object{"roles": []string{targetRole}, "permissions": "0"}
	if !until.IsZero() {
		target["communication_disabled_until"] = until
	}
	payload, err := json.Marshal(object{
		"id": banID, "application_id": testAppID, "type": 2, "token": "token", "version": 1,
		"guild_id": testGuildID, "channel_id": testChannelID, "channel": object{"id": testChannelID, "type": 0},
		"member": object{"user": object{"id": testModID, "username": "moderador"}, "roles": []string{roleSupport}, "permissions": "0"},
		"data": object{
			"id": "700000000000000000", "name": "retirar-timeout", "type": 1, "options": options,
			"resolved": object{
				"users":   object{testTargetID: object{"id": testTargetID, "username": "alvo"}},
				"members": object{testTargetID: target},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	findCommand(t, "retirar-timeout").Handler(s.SlashCommand(t, string(payload)))
}

func TestRemoveTimeout(t *testing.T) {
	muted := time.Now().Add(time.Hour)

	t.Run("sucesso", func(t *testing.T) {
		s := discordtest.New(t)
		removeTimeout(t, s, roleMember, muted, "engano")

		checkRequests(t, s, "GET "+guildPath, "GET "+botPath, "PATCH "+memberPath, "POST "+logPath, "PATCH "+replyPath)
		if r, _ := s.Find(http.MethodPatch, memberPath); r.Body != `{"communication_disabled_until":null}` {
			t.Errorf("Pedido incorreto: %s", r.Body)
		}
		checkReason(t, s, http.MethodPatch, memberPath, "@moderador: engano")
		checkLog(t, s, "🔊 Silêncio retirado", map[string]string{"Moderador": "<@" + testModID + ">", "Razão": "engano"})
		checkReply(t, s, commands.ColorSuccess, "O timeout de **alvo** foi retirado.")
	})

	t.Run("sem razão", func(t *testing.T) {
		s := discordtest.New(t)
		removeTimeout(t, s, roleMember, muted, "")
		checkReply(t, s, commands.ColorSuccess, "O timeout de **alvo** foi retirado.")
	})

	for name, until := range map[string]time.Time{"sem timeout": {}, "timeout acabado": time.Now().Add(-time.Hour)} {
		t.Run(name, func(t *testing.T) {
			s := discordtest.New(t)
			removeTimeout(t, s, roleMember, until, "")
			checkRequests(t, s, "PATCH "+replyPath)
			checkReply(t, s, commands.ColorWarning, "Esse membro não está em timeout.")
		})
	}

	t.Run("cargo superior", func(t *testing.T) {
		s := discordtest.New(t)
		removeTimeout(t, s, roleBoard, muted, "")
		checkRequests(t, s, "GET "+guildPath, "PATCH "+replyPath)
		checkReply(t, s, commands.ColorWarning, "Não podes fazer isto a um membro com um cargo igual ou superior ao teu.")
	})

	t.Run("fora do servidor", func(t *testing.T) {
		s := discordtest.New(t)
		left := defaultPeople
		left.targetLeft = true
		runCommandAs(t, s, moderationConfig(), left, "retirar-timeout", userOption("membro", testTargetID))
		checkReply(t, s, commands.ColorWarning, "Esse membro não está no servidor.")
	})

	t.Run("recusado pelo Discord", func(t *testing.T) {
		s := discordtest.New(t)
		s.Respond(http.MethodPatch, memberPath, http.StatusForbidden, `{"code": 50013}`)
		removeTimeout(t, s, roleMember, muted, "")
		checkReply(t, s, commands.ColorError, "O bot não tem permissão para isto.")
	})
}

func TestRemoveTimeoutDefinition(t *testing.T) {
	cmd, timeout := findCommand(t, "retirar-timeout"), findCommand(t, "timeout")
	if !slices.Equal(cmd.RequiredRoles, timeout.RequiredRoles) {
		t.Errorf("Os cargos deviam ser os do /timeout: %v", cmd.RequiredRoles)
	}
	member, ok := cmd.Definition.Options[0].(discord.ApplicationCommandOptionUser)
	if !ok || member.Name != "membro" || !member.Required {
		t.Errorf("Primeira opção incorreta: %+v", cmd.Definition.Options[0])
	}
	checkReasonOption(t, cmd.Definition.Options[1], false)
}

// checkReasonOption verifica a opção "razao" de um comando
func checkReasonOption(t *testing.T, opt discord.ApplicationCommandOption, required bool) {
	t.Helper()
	reason, ok := opt.(discord.ApplicationCommandOptionString)
	if !ok || reason.Name != "razao" || reason.Required != required || reason.MaxLength == nil || *reason.MaxLength != 512 {
		t.Errorf("Opção 'razao' incorreta: %+v", opt)
	}
}

// TestTimeoutAutocomplete verifica os tempos sugeridos
func TestTimeoutAutocomplete(t *testing.T) {
	tests := []struct {
		typed string
		want  [][2]string // nome e valor
	}{
		{"", [][2]string{{"10 minutos", "10m"}, {"1 hora", "1h"}, {"1 dia", "1d"}, {"7 dias", "7d"}, {"28 dias", "28d"}}},
		{"1", [][2]string{{"10 minutos", "10m"}, {"1 hora", "1h"}, {"1 dia", "1d"}}},
		{"DIA", [][2]string{{"1 dia", "1d"}, {"7 dias", "7d"}, {"28 dias", "28d"}}},
		{"1h", [][2]string{{"1 hora", "1h"}}},
		{"1h30m", [][2]string{{"1 hora e 30 minutos", "1h30m"}}},
		{"7D", [][2]string{{"7 dias", "7d"}}},
		{"29d", nil},
		{"ontem", nil},
	}
	for _, tt := range tests {
		t.Run("tempo="+tt.typed, func(t *testing.T) {
			s := discordtest.New(t)
			var i discord.AutocompleteInteraction
			err := json.Unmarshal(fmt.Appendf(nil, `{
				"id": "610000000000000000", "application_id": %q, "type": 4, "token": "token", "version": 1,
				"guild_id": %q, "channel_id": %q, "channel": {"id": %[3]q, "type": 0},
				"member": {"user": {"id": %q, "username": "moderador"}, "roles": [], "permissions": "0"},
				"data": {"id": "700000000000000000", "name": "timeout", "type": 1, "options": [{"name": "tempo", "type": 3, "value": %q, "focused": true}]}
			}`, testAppID, testGuildID, testChannelID, testModID, tt.typed), &i)
			if err != nil {
				t.Fatal(err)
			}
			click := clickEvent(t, s, "x", testModID, roleSupport) // responde no mesmo path
			findCommand(t, "timeout").Autocomplete(&events.AutocompleteInteractionCreate{
				GenericEvent: click.GenericEvent, AutocompleteInteraction: i, Respond: click.Respond,
			})

			r, ok := s.Find(http.MethodPost, clickPath)
			if !ok {
				t.Fatal("As sugestões não foram enviadas.")
			}
			var body struct {
				Type int `json:"type"`
				Data struct {
					Choices []struct{ Name, Value string } `json:"choices"`
				} `json:"data"`
			}
			if err := json.Unmarshal([]byte(r.Body), &body); err != nil {
				t.Fatal(err)
			}
			if body.Type != 8 || body.Data.Choices == nil {
				t.Fatalf("Resposta incorreta: %s", r.Body)
			}
			var got [][2]string
			for _, choice := range body.Data.Choices {
				got = append(got, [2]string{choice.Name, choice.Value})
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("Sugestões incorretas. Esperado: %q, Encontrado: %q", tt.want, got)
			}
		})
	}
}
