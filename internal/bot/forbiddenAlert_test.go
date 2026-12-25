package bot

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf16"

	"NEEI-DiscordBot/internal/commands"
	"NEEI-DiscordBot/internal/discordtest"
)

const (
	banPath      = "/guilds/10/bans/40"
	followUpPath = "/webhooks/2/tok"
	alertPath    = "/channels/50/messages/3"
	botPath      = "/guilds/10/members/100000000000000000"
	guildRoles   = `{"id": "10", "owner_id": "999", "roles": [
		{"id": "200", "position": 1}, {"id": "102", "position": 5}, {"id": "101", "position": 9}, {"id": "110", "position": 10}]}`
)

// alertButton é o clique de um moderador num botão do alerta sobre a ana
func alertButton(customID, roles string) string {
	return fmt.Sprintf(`{
		"id": "1", "application_id": "2", "type": 3, "token": "tok", "version": 1,
		"guild_id": "10", "channel_id": "50", "channel": {"id": "50", "type": 0, "name": "registo"},
		"member": {"user": {"id": "41", "username": "rui", "discriminator": "0"}, "roles": [%s], "permissions": "0"},
		"message": {"id": "3", "channel_id": "50", "author": {"id": "2", "username": "bot"},
			"embeds": [{"title": "🔇 Silenciado no canal proibido", "fields": [{"name": "Membro", "value": "ana"}]}],
			"components": [{"type": 1, "components": [{"type": 2, "style": 4, "label": "Banir", "custom_id": "forbiddenBan:40"}]}]},
		"data": {"component_type": 2, "custom_id": %q}
	}`, roles, customID)
}

// newAlert cria um canal proibido com os botões ligados e a ana no servidor
func newAlert(t *testing.T) (*forbiddenChannel, *discordtest.Server) {
	t.Helper()
	f, s := newForbidden(t)
	f.registerButtons()
	s.Respond("GET", "/guilds/10", 200, guildRoles)
	s.Respond("GET", botPath, 200, `{"user": {"id": "100000000000000000"}, "roles": ["110"]}`)
	respondAna(s, alertEnd)
	return f, s
}

// alertEnd é o fim do silêncio dos alertas de teste
var alertEnd = time.Now().Add(time.Hour).Truncate(time.Second)

// respondAna põe a ana no servidor, silenciada até esta hora
func respondAna(s *discordtest.Server, until time.Time) {
	s.Respond("GET", memberPath, 200, fmt.Sprintf(`{"user": {"id": "40", "username": "ana"}, "roles": ["200"], "communication_disabled_until": %q}`, until.Format(time.RFC3339)))
}

// complete carrega num botão do alerta e, no de banir, confirma
func complete(t *testing.T, f *forbiddenChannel, s *discordtest.Server, customID, roles string) {
	t.Helper()
	press(t, f, s, customID, roles)
	if strings.HasPrefix(customID, "forbiddenBan:") {
		press(t, f, s, "forbiddenBanConfirm:1", roles)
	}
}

// lastReplyText lê a última edição da confirmação do ban
func lastReplyText(t *testing.T, s *discordtest.Server) string {
	t.Helper()
	var m message
	for _, r := range s.Requests() {
		if r.Method == "PATCH" && r.Path == originalPath {
			m = message{}
			if err := json.Unmarshal([]byte(r.Body), &m); err != nil {
				t.Fatal(err)
			}
		}
	}
	if len(m.Components) != 0 {
		t.Error("A confirmação devia ficar sem botões")
	}
	return m.text()
}

func press(t *testing.T, f *forbiddenChannel, s *discordtest.Server, customID, roles string) {
	t.Helper()
	handleButtonInteraction(s.Component(t, alertButton(customID, roles)), f.cfg)
}

var alertButtons = []struct{ customID, method, path, done string }{
	{"forbiddenBan:40", "PUT", banPath, "🔨 Banido"},
	{"forbiddenKick:40", "DELETE", memberPath, "👢 Expulso"},
	{fmt.Sprintf("forbiddenRelease:40:%d", alertEnd.Unix()), "PATCH", memberPath, "🔊 Silêncio retirado"},
}

func TestAlertButtons(t *testing.T) {
	for _, tt := range alertButtons {
		t.Run(tt.customID, func(t *testing.T) {
			f, s := newAlert(t)
			complete(t, f, s, tt.customID, `"102"`)

			wantType := 6 // Confirmar sem mudar nada
			if tt.path == banPath {
				wantType = 4 // O pedido de confirmação
			}
			if res := body[response](t, s, "POST", callbackPath); res.Type != wantType || position(s, "POST", callbackPath) != 0 {
				t.Errorf("O botão devia ser confirmado antes de tudo, Encontrado: %+v", s.Requests())
			}
			r, ok := s.Find(tt.method, tt.path)
			if !ok {
				t.Fatalf("A ação não foi feita: %+v", s.Requests())
			}
			if reason := r.Header.Get("X-Audit-Log-Reason"); !strings.Contains(reason, "rui") || !strings.Contains(reason, "canal") {
				t.Errorf("Razão incorreta: %q", reason)
			}

			edited, _ := s.Find("PATCH", alertPath)
			if !strings.Contains(edited.Body, `"components":[]`) {
				t.Errorf("Os botões deviam desaparecer: %s", edited.Body)
			}
			alert := body[alertBody](t, s, "PATCH", alertPath)
			if got := alert.field("Resultado"); !strings.HasPrefix(got, tt.done+" por <@41>") || alert.field("Membro") != "ana" {
				t.Errorf("O alerta devia manter os dados e dizer quem fez o quê: %+v", alert)
			}

			// Um segundo clique, ainda com a mensagem antiga, já não faz nada
			press(t, f, s, "forbiddenKick:40", `"102"`)
			if n := count(s, "PATCH", alertPath); n != 1 {
				t.Errorf("O alerta só devia ser tratado uma vez, foi %d", n)
			}
		})
	}
}

func TestAlertButtonRefused(t *testing.T) {
	const higherRank = `{"user": {"id": "40", "username": "ana"}, "roles": ["101"]}`

	for _, tt := range alertButtons {
		t.Run(tt.customID+" sem o cargo", func(t *testing.T) {
			f, s := newAlert(t)
			press(t, f, s, tt.customID, `"200", "105"`)
			expectEphemeral(t, s, "Acesso restrito aos cargos autorizados.")
		})

		for name, refuse := range map[string]func(*discordtest.Server){
			"cargo superior":         func(s *discordtest.Server) { s.Respond("GET", memberPath, 200, higherRank) },
			"membro desconhecido":    func(s *discordtest.Server) { s.Respond("GET", memberPath, 500, `{}`) },
			"cargos desconhecidos":   func(s *discordtest.Server) { s.Respond("GET", "/guilds/10", 403, missingPerms) },
			"bot com cargo inferior": func(s *discordtest.Server) { s.Respond("GET", botPath, 200, `{"roles": ["200"]}`) },
			"bot sem permissão":      func(s *discordtest.Server) { s.Respond(tt.method, tt.path, 403, missingPerms) },
		} {
			t.Run(tt.customID+" "+name, func(t *testing.T) {
				f, s := newAlert(t)
				refuse(s)
				complete(t, f, s, tt.customID, `"102"`)

				if tt.path == banPath {
					if lastReplyText(t, s) == "" {
						t.Error("Esperava uma explicação na confirmação")
					}
				} else if res := body[message](t, s, "POST", followUpPath); res.Flags != 64 || res.Content == "" {
					t.Errorf("Esperava uma explicação ephemeral, Encontrado: %+v", res)
				}
				if count(s, "PATCH", alertPath) != 0 {
					t.Error("O alerta não devia mudar")
				}
				if name != "bot sem permissão" && count(s, tt.method, tt.path) != 0 {
					t.Error("A ação não devia ter sido tentada")
				}

				// O alerta continua a funcionar
				s.Respond("GET", "/guilds/10", 200, guildRoles)
				s.Respond("GET", botPath, 200, `{"roles": ["110"]}`)
				respondAna(s, alertEnd)
				s.Respond(tt.method, tt.path, 200, `{}`)
				complete(t, f, s, tt.customID, `"102"`)
				if count(s, "PATCH", alertPath) != 1 {
					t.Error("O segundo clique devia funcionar")
				}
			})
		}
	}

	t.Run("ID inválido", func(t *testing.T) {
		f, s := newAlert(t)
		press(t, f, s, "forbiddenBan:ana", `"102"`)
		expectEphemeral(t, s, "Erro interno do bot.")
	})

	t.Run("confirmação falha", func(t *testing.T) {
		f, s := newAlert(t)
		s.Respond("POST", callbackPath, 404, `{"code": 10062, "message": "Unknown interaction"}`)
		press(t, f, s, "forbiddenKick:40", `"102"`)
		if count(s, "DELETE", memberPath) != 0 || !f.claim(3) {
			t.Error("Sem confirmar o clique, nada devia ser feito e o alerta devia ficar livre")
		}
	})
}

// TestAlertButtonRoles verifica que cada botão segue os cargos do seu comando
func TestAlertButtonRoles(t *testing.T) {
	f, s := newAlert(t)
	commands.CommandMap["timeout"] = commands.BotCommand{RequiredRoles: []string{"106"}}
	press(t, f, s, "forbiddenBan:40", `"106"`)
	expectEphemeral(t, s, "Acesso restrito aos cargos autorizados.")
}

func TestAlertButtonTargetLeft(t *testing.T) {
	for _, tt := range alertButtons {
		t.Run(tt.customID, func(t *testing.T) {
			f, s := newAlert(t)
			s.Respond("GET", memberPath, 404, unknownMember)
			s.Respond("GET", "/users/40", 200, `{"id": "40", "username": "ana"}`)
			complete(t, f, s, tt.customID, `"102"`)

			if done := count(s, tt.method, tt.path) == 1; done != (tt.path == banPath) {
				t.Errorf("Ação feita: %t", done)
			}
			if tt.path == banPath {
				if log := body[alertBody](t, s, "POST", logPath); !strings.Contains(log.field("Membro"), "ana") {
					t.Errorf("O registo devia ter o nome: %+v", log)
				}
			} else if res := body[message](t, s, "POST", followUpPath); res.Content != "Esse membro não está no servidor." {
				t.Errorf("Resposta incorreta: %q", res.Content)
			}
		})
	}
}

func TestAlertButtonsTogether(t *testing.T) {
	f, s := newAlert(t)
	var group sync.WaitGroup
	press(t, f, s, "forbiddenBan:40", `"102"`)
	for _, id := range []string{"forbiddenBanConfirm:1", "forbiddenKick:40", "forbiddenBanConfirm:1", "forbiddenRelease:40"} {
		e := s.Component(t, alertButton(id, `"102"`))
		group.Go(func() { handleButtonInteraction(e, f.cfg) })
	}
	group.Wait()

	if n := count(s, "PUT", banPath) + count(s, "DELETE", memberPath) + count(s, "PATCH", memberPath); n != 1 {
		t.Fatalf("Só um moderador devia agir, agiram %d", n)
	}
	if n := count(s, "PATCH", alertPath); n != 1 {
		t.Fatalf("O alerta devia mudar uma vez, mudou %d", n)
	}
}

func TestAlertEditFails(t *testing.T) {
	f, s := newAlert(t)
	s.Respond("PATCH", alertPath, 500, `{}`)
	press(t, f, s, "forbiddenKick:40", `"102"`)
	press(t, f, s, "forbiddenBan:40", `"102"`)

	if res := body[message](t, s, "POST", followUpPath); !strings.Contains(res.Content, "não foi possível atualizar o alerta") {
		t.Errorf("O moderador devia saber que o alerta não mudou: %q", res.Content)
	}
	if count(s, "DELETE", memberPath) != 1 || count(s, "PUT", banPath) != 0 {
		t.Error("A ação já feita não devia ser seguida de outra")
	}
}

// TestReleaseThenForbidden verifica que quem foi libertado volta a dar um alerta
func TestReleaseThenForbidden(t *testing.T) {
	f, s := newAlert(t)
	f.onMessage(s.GuildMessage(t, guildMessage("21", 60, "")))
	press(t, f, s, fmt.Sprintf("forbiddenRelease:40:%d", alertEnd.Unix()), `"102"`)
	f.onMessage(s.GuildMessage(t, guildMessage("21", 61, "")))
	// Dois alertas e o registo do silêncio retirado
	if n := count(s, "POST", logPath); n != 3 {
		t.Fatalf("Esperava 3 mensagens no registo, Encontrado: %d", n)
	}
}

func TestCodeBlock(t *testing.T) {
	for _, text := range []string{"``` https://burla.example ```", strings.Repeat("`", 2000), strings.Repeat("😀", 2000)} {
		got := codeBlock(text)
		if strings.Count(got, "```") != 2 || !strings.HasPrefix(got, "```\n") || !strings.HasSuffix(got, "\n```") {
			t.Errorf("O texto não devia fechar o bloco: %q", got)
		}
		if n := len(utf16.Encode([]rune(got))); n > 1024 {
			t.Errorf("O campo passa o limite do Discord: %d", n)
		}
	}
}

func TestEnsureWarning(t *testing.T) {
	const own = `{"id": "1", "author": {"id": "100000000000000000"}}`
	for _, tt := range []struct {
		name, channel string
		status        int
		messages      string
		reads, posts  int
	}{
		{"canal vazio", "21", 200, `[]`, 1, 1},
		{"só mensagens de outros", "21", 200, `[{"id": "2", "author": {"id": "40"}}]`, 1, 1},
		{"já publicado", "21", 200, `[{"id": "2", "author": {"id": "40"}}, ` + own + `]`, 1, 0},
		{"sem acesso", "21", 403, missingPerms, 1, 0},
		{"por configurar", "", 200, `[]`, 0, 0},
		{"ID inválido", "abc", 200, `[]`, 0, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f, s := newForbidden(t)
			f.cfg.MuteChannelID = tt.channel
			s.Respond("GET", forbiddenPath, tt.status, tt.messages)
			f.ensureWarning(s.Client)
			if r, p := count(s, "GET", forbiddenPath), count(s, "POST", forbiddenPath); r != tt.reads || p != tt.posts {
				t.Fatalf("Leituras e publicações: %d, %d. Esperado: %d, %d", r, p, tt.reads, tt.posts)
			}
			if tt.posts == 1 && !strings.Contains(body[message](t, s, "POST", forbiddenPath).text(), "10 minutos") {
				t.Error("O aviso devia dizer quanto tempo dura o silêncio")
			}
		})
	}

	t.Run("publicação falha", func(t *testing.T) {
		f, s := newForbidden(t)
		s.Respond("GET", forbiddenPath, 200, `[]`)
		s.Respond("POST", forbiddenPath, 403, missingPerms)
		f.ensureWarning(s.Client)
	})
}

func TestReleaseOnlyItsMute(t *testing.T) {
	customID := fmt.Sprintf("forbiddenRelease:40:%d", alertEnd.Unix())
	for _, tt := range []struct {
		name  string
		until time.Time
		want  string // vazio: retira o silêncio
	}{
		{"arredondado", alertEnd.Add(2 * time.Second), ""},
		{"prolongado", alertEnd.Add(24 * time.Hour), "mudou depois deste alerta"},
		{"encurtado", alertEnd.Add(-30 * time.Minute), "mudou depois deste alerta"},
		{"acabado", time.Now().Add(-time.Minute), "já não está silenciado"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f, s := newAlert(t)
			respondAna(s, tt.until)
			press(t, f, s, customID, `"102"`)
			if done := count(s, "PATCH", memberPath) == 1; done != (tt.want == "") {
				t.Fatalf("Silêncio retirado: %t", done)
			}
			if tt.want != "" && !strings.Contains(body[message](t, s, "POST", followUpPath).Content, tt.want) {
				t.Errorf("Explicação incorreta: %+v", s.Requests())
			}
		})
	}

	t.Run("sem silêncio", func(t *testing.T) {
		f, s := newAlert(t)
		s.Respond("GET", memberPath, 200, `{"user": {"id": "40"}, "roles": ["200"]}`)
		press(t, f, s, customID, `"102"`)
		if count(s, "PATCH", memberPath) != 0 || !strings.Contains(body[message](t, s, "POST", followUpPath).Content, "já não está silenciado") {
			t.Errorf("Devia recusar: %+v", s.Requests())
		}
	})

	t.Run("CustomID sem fim", func(t *testing.T) {
		f, s := newAlert(t)
		press(t, f, s, "forbiddenRelease:40", `"102"`)
		expectEphemeral(t, s, "Erro interno do bot.")
	})
}

func TestBanAsksFirst(t *testing.T) {
	const confirm, cancel = "forbiddenBanConfirm:1", "forbiddenBanCancel:1"

	t.Run("pedido", func(t *testing.T) {
		f, s := newAlert(t)
		press(t, f, s, "forbiddenBan:40", `"102"`)
		res := body[response](t, s, "POST", callbackPath)
		if len(s.Requests()) != 1 || res.Data.Flags != 64 || !strings.Contains(res.Data.text(), "<@40>") {
			t.Fatalf("Só devia pedir a confirmação em privado: %+v", s.Requests())
		}
		buttons := res.Data.Components[0].Components
		if len(buttons) != 2 || buttons[0].CustomID != confirm || buttons[1].CustomID != cancel {
			t.Errorf("Botões incorretos: %+v", buttons)
		}
		if f.claimed(3) {
			t.Error("O alerta só devia ficar reservado ao confirmar")
		}
	})

	t.Run("cancelar", func(t *testing.T) {
		f, s := newAlert(t)
		press(t, f, s, "forbiddenBan:40", `"102"`)
		press(t, f, s, cancel, `"102"`)
		press(t, f, s, confirm, `"102"`)
		if count(s, "PUT", banPath) != 0 {
			t.Fatal("Um ban cancelado não devia acontecer")
		}
		complete(t, f, s, "forbiddenBan:40", `"102"`)
		if count(s, "PUT", banPath) != 1 {
			t.Error("O alerta devia continuar a funcionar")
		}
	})

	t.Run("expirado", func(t *testing.T) {
		f, s := newAlert(t)
		press(t, f, s, confirm, `"102"`)
		expectEphemeral(t, s, msgBanDismissed)
		press(t, f, s, "forbiddenKick:40", `"102"`)
		if count(s, "DELETE", memberPath) != 1 {
			t.Error("O alerta devia continuar a funcionar")
		}
	})

	t.Run("perdeu o cargo", func(t *testing.T) {
		f, s := newAlert(t)
		press(t, f, s, "forbiddenBan:40", `"102"`)
		press(t, f, s, confirm, `"200"`)
		if count(s, "PUT", banPath) != 0 {
			t.Error("Quem perdeu o cargo não devia banir")
		}
	})

	t.Run("outro tratou entretanto", func(t *testing.T) {
		f, s := newAlert(t)
		press(t, f, s, "forbiddenBan:40", `"102"`)
		press(t, f, s, "forbiddenKick:40", `"102"`)
		press(t, f, s, confirm, `"102"`)
		press(t, f, s, "forbiddenBan:40", `"102"`)
		if count(s, "PUT", banPath) != 0 || count(s, "PATCH", alertPath) != 1 {
			t.Errorf("O alerta só devia ser tratado uma vez: %+v", s.Requests())
		}
	})

	t.Run("resposta ao confirmar falha", func(t *testing.T) {
		f, s := newAlert(t)
		press(t, f, s, "forbiddenBan:40", `"102"`)
		s.Respond("POST", callbackPath, 500, `{}`)
		press(t, f, s, confirm, `"102"`)
		if count(s, "PUT", banPath) != 0 || f.claimed(3) || !strings.Contains(lastReplyText(t, s), "não foi banido") {
			t.Errorf("Devia dizer que não baniu e deixar o alerta livre: %+v", s.Requests())
		}
	})

	t.Run("alerta não atualizado", func(t *testing.T) {
		f, s := newAlert(t)
		s.Respond("PATCH", alertPath, 500, `{}`)
		complete(t, f, s, "forbiddenBan:40", `"102"`)
		if got := lastReplyText(t, s); !strings.Contains(got, "Banido, mas não foi possível atualizar o alerta") {
			t.Errorf("Resposta incorreta: %q", got)
		}
	})
}

// TestActionThenForbidden verifica que quem volta depois de ser expulso ou banido dá um alerta novo
func TestActionThenForbidden(t *testing.T) {
	for _, customID := range []string{"forbiddenKick:40", "forbiddenBan:40"} {
		f, s := newAlert(t)
		f.onMessage(s.GuildMessage(t, guildMessage("21", 60, "")))
		complete(t, f, s, customID, `"102"`)
		f.onMessage(s.GuildMessage(t, guildMessage("21", 61, "")))
		// Dois alertas e o registo do castigo
		if n := count(s, "POST", logPath); n != 3 {
			t.Errorf("%s: Esperava 3 mensagens no registo, Encontrado: %d", customID, n)
		}
	}
}
