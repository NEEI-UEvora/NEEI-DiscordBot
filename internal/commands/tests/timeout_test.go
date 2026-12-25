package tests

import (
	"NEEI-DiscordBot/internal/commands"
	"NEEI-DiscordBot/internal/config"
	"NEEI-DiscordBot/internal/discordtest"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/disgoorg/disgo/discord"
)

func TestCommandTimeout(t *testing.T) {
	mockConfig := &config.Config{
		RoleDev:         "roledev",
		RoleDirecao:     "roledirecao",
		RoleNEEI:        "roleneei",
		RolePresiDeptec: "rolepresideptec",
		RoleApoio:       "roleapoio",
	}

	// Buscamos o comando
	var commandFound commands.BotCommand
	found := false

	// Iteramos sobre os comandos
	for _, cmdConfig := range commands.ComandosLista {
		cmd := cmdConfig(mockConfig)
		if cmd.Definition.Name == "timeout" {
			commandFound = cmd
			found = true
			break
		}
	}

	// Verifica se o comando foi encontrado
	if !found {
		t.Fatal("O comando 'timeout' não foi encontrado.")
	}

	// Verifica a Descrição
	expectedDesc := "Coloca um membro em timeout"
	if commandFound.Definition.Description != expectedDesc {
		t.Fatalf("Descrição incorreta do comando 'timeout'. Esperado: %s, Encontrado: %s ", expectedDesc, commandFound.Definition.Description)
	}

	// Verifica o numero de opções (3)
	if len(commandFound.Definition.Options) != 3 {
		t.Fatalf("Esperava três opções no comando 'timeout', mas encontrou %d", len(commandFound.Definition.Options))
	}

	// Verifica a primeira opção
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

	// Verifica a segunda opção
	opt2, ok := commandFound.Definition.Options[1].(discord.ApplicationCommandOptionString)
	if !ok {
		t.Fatalf("Tipo de opção incorreto. Esperado: String, Encontrado %T", commandFound.Definition.Options[1])
	}
	if opt2.Name != "tempo" {
		t.Fatalf("Nome da opção incorreto. Esperado: 'tempo', Encontrado: '%s'", opt1.Name)
	}

	// Verifica a obrigatoriedade
	if !opt2.Required {
		t.Fatalf("A opção 'tempo' deve ser obrigatória. Esperado: true, Encontrado: %t", opt1.Required)
	}

	if !opt2.Autocomplete {
		t.Fatal("A opção 'tempo' deve sugerir valores.")
	}
	checkReasonOption(t, commandFound.Definition.Options[2], false)

	// Verifica se o Handler existe
	if commandFound.Handler == nil {
		t.Fatal("O Handler do comando é nulo.")
	}

	// Verifica o cooldown
	if commandFound.Cooldown != 3*time.Second {
		t.Fatalf("O cooldown devia ser 3, mas é: %s ", commandFound.Cooldown)
	}

	// Verifica as roles requeridas
	expectedRole := []string{"roledev", "roledirecao", "rolepresideptec", "roleapoio"}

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

// TestTimeoutHandler verifica até quando o membro fica em timeout e os tempos recusados
func TestTimeoutHandler(t *testing.T) {
	const success = "**alvo** está em timeout até <t:"
	const invalid = "Formato de tempo inválido (e.g 20s, 15m, 1h, 7d)."
	const outOfRange = "O timeout tem de estar entre 1 segundo e 28 dias."

	tests := []struct {
		tempo   string
		want    time.Duration // zero: não deve colocar em timeout
		wantMsg string
	}{
		{"20s", 20 * time.Second, success},
		{"1h30m", 90 * time.Minute, success},
		{"672h", 28 * 24 * time.Hour, success},
		{"7d", 7 * 24 * time.Hour, success},
		{"672h1s", 0, outOfRange},
		{"0s", 0, outOfRange},
		{"-5m", 0, invalid},
		{"10", 0, invalid},
		{"ontem", 0, invalid},
	}

	for _, tt := range tests {
		t.Run("tempo="+tt.tempo, func(t *testing.T) {
			s := discordtest.New(t)
			respondNotice(s)

			before := time.Now()
			runCommand(t, s, moderationConfig(), "timeout", userOption("membro", testTargetID), stringOption("tempo", tt.tempo), stringOption("razao", "spam"))
			after := time.Now()

			if tt.want == 0 {
				checkRequests(t, s, "PATCH "+replyPath)
			} else {
				checkRequests(t, s, "GET "+guildPath, "GET "+botPath, "PATCH "+memberPath, "POST "+dmPath, "POST "+noticePath, "POST "+logPath, "PATCH "+replyPath)
				checkReason(t, s, http.MethodPatch, memberPath, "@moderador: spam")
				checkLog(t, s, "🔇 Membro silenciado", map[string]string{"Até": "<t:", "Razão": "spam"})

				r, _ := s.Find(http.MethodPatch, memberPath)
				var body struct {
					Until time.Time `json:"communication_disabled_until"`
				}
				if err := json.Unmarshal([]byte(r.Body), &body); err != nil {
					t.Fatal(err)
				}

				// Damos um segundo de margem, caso as frações de segundo não sejam enviadas
				if body.Until.Before(before.Add(tt.want-time.Second)) || body.Until.After(after.Add(tt.want+time.Second)) {
					t.Errorf("Fim do timeout incorreto. Esperado: %s, Encontrado: %s", before.Add(tt.want), body.Until)
				}
			}

			if tt.want == 0 {
				checkReply(t, s, commands.ColorWarning, tt.wantMsg)
				return
			}
			checkReply(t, s, commands.ColorSuccess, tt.wantMsg)

			// O fim aparece como data e como tempo que falta
			var date, relative int64
			if _, err := fmt.Sscanf(lastReply(t, s).text(), "**alvo** está em timeout até <t:%d:f> (<t:%d:R>).", &date, &relative); err != nil {
				t.Fatal(err)
			}
			if date != relative || date < before.Add(tt.want).Unix() || date > after.Add(tt.want).Unix() {
				t.Errorf("Fim do timeout incorreto na resposta: %d e %d", date, relative)
			}
		})
	}
}

// TestTimeoutRefused verifica quem não pode ser colocado em timeout
func TestTimeoutRefused(t *testing.T) {
	t.Run("próprio", func(t *testing.T) {
		s := discordtest.New(t)
		runCommand(t, s, moderationConfig(), "timeout", userOption("membro", testModID), stringOption("tempo", "1h"))
		checkRequests(t, s, "PATCH "+replyPath)
		checkReply(t, s, commands.ColorWarning, "Não te podes silenciar a ti próprio.")
	})

	t.Run("administrador", func(t *testing.T) {
		s := discordtest.New(t)
		e := s.SlashCommand(t, fmt.Sprintf(`{
			"id": "600000000000000000", "application_id": %q, "type": 2, "token": "token", "version": 1,
			"guild_id": %q, "channel_id": %q, "channel": {"id": %[3]q, "type": 0},
			"member": {"user": {"id": %q, "username": "moderador"}, "roles": [], "permissions": "0"},
			"data": {
				"id": "700000000000000000", "name": "timeout", "type": 1,
				"options": [{"name": "membro", "type": 6, "value": %[5]q}, {"name": "tempo", "type": 3, "value": "1h"}],
				"resolved": {"users": {%[5]q: {"id": %[5]q, "username": "alvo"}}, "members": {%[5]q: {"roles": [], "permissions": "8"}}}
			}
		}`, testAppID, testGuildID, testChannelID, testModID, testTargetID))
		findCommand(t, "timeout").Handler(e)
		checkRequests(t, s, "PATCH "+replyPath)
		checkReply(t, s, commands.ColorWarning, "O Discord não permite silenciar administradores.")
	})
}
