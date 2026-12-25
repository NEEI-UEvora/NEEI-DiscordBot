package bot

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"NEEI-DiscordBot/internal/commands"
	"NEEI-DiscordBot/internal/discordtest"

	"github.com/disgoorg/snowflake/v2"
)

const (
	memberPath     = "/guilds/10/members/40"
	logPath        = "/channels/50/messages"
	forbiddenPath  = "/channels/21/messages"
	dmPath         = "/channels/90/messages"
	missingPerms   = `{"code": 50013, "message": "Missing Permissions"}`
	unknownMember  = `{"code": 10007, "message": "Unknown Member"}`
	unknownMessage = `{"code": 10008, "message": "Unknown Message"}`
)

// useRealCommands regista os comandos verdadeiros durante o teste, porque são eles que dizem quem é moderador
func useRealCommands(t *testing.T) {
	t.Helper()
	oldMap, oldList := commands.CommandMap, commands.ComandosApresentar
	commands.CommandMap, commands.ComandosApresentar = map[string]commands.BotCommand{}, nil
	t.Cleanup(func() { commands.CommandMap, commands.ComandosApresentar = oldMap, oldList })
	commands.InitCommands(testConfig())
}

// newForbidden cria um canal proibido com o canal de registo e o DM a funcionar
func newForbidden(t *testing.T) (*forbiddenChannel, *discordtest.Server) {
	t.Helper()
	useRealCommands(t)
	cfg := testConfig()
	cfg.LogChannelID = "50"
	s := discordtest.New(t)
	s.Respond("POST", "/users/@me/channels", 200, `{"id": "90", "type": 1}`)
	return newForbiddenChannel(cfg), s
}

func guildMessage(channel string, id snowflake.ID, roles string) string {
	return fmt.Sprintf(`{"id": "%d", "channel_id": %q, "guild_id": "10", "content": "",
		"author": {"id": "40", "username": "ana"}, "member": {"roles": [%s]}}`, id, channel, roles)
}

func count(s *discordtest.Server, method, path string) (n int) {
	for _, r := range s.Requests() {
		if r.Method == method && r.Path == path {
			n++
		}
	}
	return n
}

// position devolve a ordem do primeiro pedido
func position(s *discordtest.Server, method, path string) int {
	return slices.IndexFunc(s.Requests(), func(r discordtest.Request) bool { return r.Method == method && r.Path == path })
}

// alertBody tem os campos do alerta que os testes verificam
type alertBody struct {
	Embeds []struct {
		Title  string `json:"title"`
		Fields []struct {
			Name  string `json:"name"`
			Value string `json:"value"`
		} `json:"fields"`
	} `json:"embeds"`
	Components []component `json:"components"`
}

func (a alertBody) field(name string) string {
	for _, field := range a.Embeds[0].Fields {
		if field.Name == name {
			return field.Value
		}
	}
	return ""
}

func TestForbiddenMessage(t *testing.T) {
	f, s := newForbidden(t)
	s.Respond("GET", forbiddenPath+"/63", 200, `{"id": "63", "content": "Nitro grátis"}`)
	before := time.Now()
	f.onMessage(s.GuildMessage(t, guildMessage("20", 60, `"200"`)))
	f.onMessage(s.GuildMessage(t, guildMessage("20", 61, `"200"`)))
	f.onMessage(s.GuildMessage(t, guildMessage("23", 62, `"200"`)))
	// Só pergunta uma vez que canal é cada um
	if r := s.Requests(); len(r) != 2 || r[0].Path != "/channels/20" || r[1].Path != "/channels/23" {
		t.Fatalf("Fora do canal proibido não devia acontecer nada, Encontrado: %+v", r)
	}
	f.onMessage(s.GuildMessage(t, guildMessage("21", 63, `"200"`)))

	member := body[struct {
		Until time.Time `json:"communication_disabled_until"`
	}](t, s, "PATCH", memberPath)
	if d := member.Until.Sub(before); d < 10*time.Minute-time.Second || d > 11*time.Minute {
		t.Errorf("O timeout devia ser de 10 minutos, mas é de %s", d)
	}

	bulk := body[struct {
		Messages []string `json:"messages"`
	}](t, s, "POST", "/channels/20/messages/bulk-delete")
	if !slices.Equal(bulk.Messages, []string{"60", "61"}) {
		t.Errorf("Mensagens apagadas em conjunto incorretas: %v", bulk.Messages)
	}
	for _, path := range []string{"/channels/23/messages/62", forbiddenPath + "/63"} {
		if count(s, "DELETE", path) != 1 {
			t.Errorf("A mensagem %s devia ter sido apagada uma vez", path)
		}
	}

	mute, read, deletion := position(s, "PATCH", memberPath), position(s, "GET", forbiddenPath+"/63"), position(s, "DELETE", forbiddenPath+"/63")
	if mute < 0 || read < mute || deletion < read {
		t.Errorf("A ordem devia ser silenciar, ler e apagar, Encontrado: %+v", s.Requests())
	}

	if n := count(s, "POST", logPath); n != 1 {
		t.Fatalf("Esperava um só registo, Encontrado: %d", n)
	}
	alert := body[alertBody](t, s, "POST", logPath)
	if alert.Embeds[0].Title != "🔇 Silenciado no canal proibido" {
		t.Errorf("Título incorreto: %q", alert.Embeds[0].Title)
	}
	for name, want := range map[string]string{
		"Membro":             "<@40> (`ana`)",
		"Conta criada":       "<t:1420070400:R>",
		"Silenciado até":     fmt.Sprintf("<t:%d:f>", member.Until.Unix()),
		"Mensagens apagadas": "4 em 3 canais",
		"Mensagem":           "```\nNitro grátis\n```",
	} {
		if got := alert.field(name); got != want {
			t.Errorf("%s: Esperado %q, Encontrado %q", name, want, got)
		}
	}
	var ids []string
	for _, b := range alert.Components[0].Components {
		ids = append(ids, b.Label+" "+b.CustomID)
	}
	if want := []string{"Banir forbiddenBan:40", "Expulsar forbiddenKick:40", fmt.Sprintf("Retirar silêncio forbiddenRelease:40:%d", member.Until.Unix())}; !slices.Equal(ids, want) {
		t.Errorf("Botões incorretos: %v", ids)
	}

	notice := body[message](t, s, "POST", dmPath).text()
	if !strings.Contains(notice, "<#21>") || !strings.Contains(notice, "palavra-passe") {
		t.Errorf("O aviso privado devia explicar a razão, Encontrado: %q", notice)
	}
}

func TestForbiddenMessageFailures(t *testing.T) {
	t.Run("silêncio recusado", func(t *testing.T) {
		f, s := newForbidden(t)
		s.Respond("PATCH", memberPath, 403, missingPerms)
		f.onMessage(s.GuildMessage(t, guildMessage("21", 60, "")))

		if count(s, "DELETE", forbiddenPath+"/60") != 1 {
			t.Error("A mensagem devia ser apagada na mesma")
		}
		alert := body[alertBody](t, s, "POST", logPath)
		if !strings.Contains(alert.Embeds[0].Title, "Falha") || !strings.Contains(alert.field("Silenciado até"), "Não foi silenciado") {
			t.Errorf("O alerta devia dizer que o silêncio falhou: %+v", alert)
		}
		if alert.field("Mensagens apagadas") != "1 em 1 canal" {
			t.Errorf("Contagem incorreta: %q", alert.field("Mensagens apagadas"))
		}
		if n := len(alert.Components[0].Components); n != 2 {
			t.Errorf("Sem silêncio, só devia haver dois botões, há %d", n)
		}
		if count(s, "POST", dmPath) != 0 {
			t.Error("Quem não foi silenciado não devia receber o aviso")
		}
	})

	t.Run("um canal falha", func(t *testing.T) {
		f, s := newForbidden(t)
		s.Respond("POST", "/channels/20/messages/bulk-delete", 403, missingPerms)
		s.Respond("DELETE", "/channels/24/messages/64", 404, unknownMessage)
		for id, channel := range map[snowflake.ID]string{60: "20", 61: "20", 62: "23", 64: "24"} {
			f.onMessage(s.GuildMessage(t, guildMessage(channel, id, "")))
		}
		f.onMessage(s.GuildMessage(t, guildMessage("21", 63, "")))

		if count(s, "DELETE", "/channels/23/messages/62") != 1 || count(s, "DELETE", forbiddenPath+"/63") != 1 {
			t.Error("Os outros canais deviam ser limpos")
		}
		// Uma mensagem que já não existia não conta como apagada nem como falha
		got := body[alertBody](t, s, "POST", logPath).field("Mensagens apagadas")
		if !strings.HasPrefix(got, "2 em 2 canais\n") || !strings.Contains(got, "(1)") {
			t.Errorf("Contagem incorreta: %q", got)
		}
	})

	t.Run("texto e DM indisponíveis", func(t *testing.T) {
		f, s := newForbidden(t)
		s.Respond("GET", forbiddenPath+"/60", 403, missingPerms)
		s.Respond("POST", "/users/@me/channels", 403, missingPerms)
		f.onMessage(s.GuildMessage(t, guildMessage("21", 60, "")))
		if alert := body[alertBody](t, s, "POST", logPath); alert.field("Mensagem") != "" || alert.field("Mensagens apagadas") != "1 em 1 canal" {
			t.Errorf("O alerta devia sair sem o texto: %+v", alert)
		}
	})

	t.Run("sem canal de registo", func(t *testing.T) {
		f, s := newForbidden(t)
		f.cfg.LogChannelID = ""
		f.onMessage(s.GuildMessage(t, guildMessage("21", 60, "")))
		if count(s, "PATCH", memberPath) != 1 || count(s, "DELETE", forbiddenPath+"/60") != 1 {
			t.Errorf("O castigo não devia depender do canal de registo: %+v", s.Requests())
		}
	})
}

func TestForbiddenBurst(t *testing.T) {
	f, s := newForbidden(t)
	var group sync.WaitGroup
	for id := range snowflake.ID(8) {
		e := s.GuildMessage(t, guildMessage([]string{"21", "20"}[id%2], 60+id, ""))
		group.Go(func() { f.onMessage(e) })
	}
	group.Wait()

	if a, m, d := count(s, "POST", logPath), count(s, "PATCH", memberPath), count(s, "POST", dmPath); a != 1 || m != 1 || d != 1 {
		t.Fatalf("Esperava um alerta, um silêncio e um aviso, Encontrado: %d, %d, %d", a, m, d)
	}

	// Todas as mensagens são apagadas, mesmo as que chegaram depois do primeiro alerta
	var deleted int
	for _, r := range s.Requests() {
		var bulk struct{ Messages []string }
		if strings.HasSuffix(r.Path, "/bulk-delete") {
			_ = json.Unmarshal([]byte(r.Body), &bulk)
			deleted += len(bulk.Messages)
		} else if r.Method == "DELETE" {
			deleted++
		}
	}
	if deleted != 8 {
		t.Fatalf("Deviam ser apagadas 8 mensagens, foram %d", deleted)
	}
}

func TestForbiddenFollowUp(t *testing.T) {
	// Uma mensagem enviada bem depois do silêncio só é possível se alguém o tiver retirado
	later := snowflake.New(time.Now().Add(30 * time.Second))

	t.Run("conversa normal depois de libertado", func(t *testing.T) {
		f, s := newForbidden(t)
		f.onMessage(s.GuildMessage(t, guildMessage("21", 60, "")))
		f.onMessage(s.GuildMessage(t, guildMessage("20", later, "")))
		if count(s, "DELETE", "/channels/20/messages/"+later.String()) != 0 {
			t.Error("A mensagem não devia ser apagada")
		}
	})

	t.Run("volta ao canal proibido", func(t *testing.T) {
		f, s := newForbidden(t)
		f.onMessage(s.GuildMessage(t, guildMessage("21", 60, "")))
		f.onMessage(s.GuildMessage(t, guildMessage("21", later, "")))
		if count(s, "PATCH", memberPath) != 2 || count(s, "DELETE", forbiddenPath+"/"+later.String()) != 1 {
			t.Error("Devia ser silenciado outra vez e a mensagem apagada")
		}
		if n := count(s, "POST", logPath); n != 1 {
			t.Errorf("No mesmo minuto só devia haver um alerta, houve %d", n)
		}
	})

	t.Run("passado um minuto", func(t *testing.T) {
		f, s := newForbidden(t)
		f.onMessage(s.GuildMessage(t, guildMessage("21", 60, "")))
		f.incidents[40].start = time.Now().Add(-incidentWindow - time.Second)
		f.onMessage(s.GuildMessage(t, guildMessage("21", 61, "")))
		if n := count(s, "POST", logPath); n != 2 {
			t.Errorf("Devia haver um alerta novo, houve %d", n)
		}
	})
}

func TestForbiddenClean(t *testing.T) {
	f, s := newForbidden(t)
	f.onMessage(s.GuildMessage(t, guildMessage("21", 60, "")))
	f.onMessage(s.GuildMessage(t, guildMessage("20", snowflake.New(time.Now().Add(30*time.Second)), "")))
	f.claim(3)

	f.clean(time.Now())
	if len(f.incidents) != 1 || len(f.claims) != 1 {
		t.Fatal("O que é recente devia ficar")
	}
	f.clean(time.Now().Add(claimWindow + time.Minute))
	if len(f.incidents) != 0 || len(f.claims) != 0 || len(f.messages.Take(40, time.Now())) != 0 {
		t.Fatal("O que é antigo devia ser esquecido")
	}
}

func TestMessageIgnored(t *testing.T) {
	tests := []struct{ name, payload string }{
		{"bot", `{"id": "60", "channel_id": "21", "guild_id": "10", "author": {"id": "2", "username": "bot", "bot": true}, "member": {"roles": []}}`},
		{"membro do NEEI", guildMessage("21", 60, `"200", "105"`)},
		{"cargo que pode usar o /timeout", guildMessage("21", 60, `"102"`)},
		{"webhook sem membro", `{"id": "60", "channel_id": "21", "guild_id": "10", "webhook_id": "70", "author": {"id": "70", "username": "webhook"}}`},
		{"outro canal", guildMessage("20", 60, "")},
		{"mensagem que não se pode apagar", `{"id": "60", "type": 21, "channel_id": "21", "guild_id": "10", "author": {"id": "40", "username": "ana"}, "member": {"roles": []}}`},
		{"entrada no servidor", `{"id": "60", "type": 7, "channel_id": "21", "guild_id": "10", "author": {"id": "40", "username": "ana"}, "member": {"roles": []}}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f, s := newForbidden(t)
			f.onMessage(s.GuildMessage(t, tt.payload))
			// Saber que canal é não é agir
			if r := s.Requests(); len(r) != count(s, "GET", "/channels/20") {
				t.Fatalf("A mensagem devia ser ignorada, mas o bot fez: %+v", r)
			}
		})
	}
}

// TestForbiddenEmptyRoles verifica que cargos por configurar não isentam ninguém
func TestForbiddenEmptyRoles(t *testing.T) {
	f, s := newForbidden(t)
	f.cfg.RoleNEEI = ""
	commands.CommandMap["timeout"] = commands.BotCommand{RequiredRoles: []string{"", ""}}
	f.onMessage(s.GuildMessage(t, guildMessage("21", 60, "")))
	if count(s, "PATCH", memberPath) != 1 {
		t.Fatal("Um membro sem cargos devia ser silenciado")
	}
}

func TestForbiddenThread(t *testing.T) {
	const thread = `{"id": "25", "type": 11, "guild_id": "10", "parent_id": "%s", "name": "conversa", "thread_metadata": {}}`

	t.Run("do canal proibido", func(t *testing.T) {
		f, s := newForbidden(t)
		s.Respond("GET", "/channels/25", 200, fmt.Sprintf(thread, "21"))
		f.onMessage(s.GuildMessage(t, guildMessage("25", 60, "")))
		f.onMessage(s.GuildMessage(t, guildMessage("25", 61, "")))
		if count(s, "PATCH", memberPath) != 1 || count(s, "DELETE", "/channels/25/messages/60") != 1 || count(s, "DELETE", "/channels/25/messages/61") != 1 {
			t.Errorf("A thread devia contar como o canal proibido: %+v", s.Requests())
		}
		if n := count(s, "GET", "/channels/25"); n != 1 {
			t.Errorf("O canal só devia ser lido uma vez, foi %d", n)
		}
	})

	t.Run("de outro canal", func(t *testing.T) {
		f, s := newForbidden(t)
		s.Respond("GET", "/channels/25", 200, fmt.Sprintf(thread, "20"))
		f.onMessage(s.GuildMessage(t, guildMessage("25", 60, "")))
		if count(s, "PATCH", memberPath) != 0 {
			t.Error("Uma thread de outro canal não devia silenciar ninguém")
		}
	})

	t.Run("leitura falha", func(t *testing.T) {
		f, s := newForbidden(t)
		s.Respond("GET", "/channels/25", 500, `{}`)
		f.onMessage(s.GuildMessage(t, guildMessage("25", 60, "")))
		s.Respond("GET", "/channels/25", 200, fmt.Sprintf(thread, "21"))
		f.onMessage(s.GuildMessage(t, guildMessage("25", 61, "")))
		if count(s, "PATCH", memberPath) != 1 {
			t.Error("Uma falha não devia ficar lembrada")
		}
	})

	t.Run("limite", func(t *testing.T) {
		f, s := newForbidden(t)
		for id := range snowflake.ID(maxKnownChannels) {
			f.channels[1000+id] = false
		}
		f.onMessage(s.GuildMessage(t, guildMessage("20", 60, "")))
		if len(f.channels) != 1 {
			t.Errorf("Os canais lembrados deviam ter um limite, há %d", len(f.channels))
		}
	})
}

func TestForbiddenLongerTimeout(t *testing.T) {
	respond := func(s *discordtest.Server, until time.Time) {
		s.Respond("GET", memberPath, 200, fmt.Sprintf(`{"user": {"id": "40"}, "communication_disabled_until": %q}`, until.Format(time.RFC3339)))
	}

	t.Run("mais longo", func(t *testing.T) {
		f, s := newForbidden(t)
		until := time.Now().Add(7 * 24 * time.Hour)
		respond(s, until)
		f.onMessage(s.GuildMessage(t, guildMessage("21", 60, "")))
		if count(s, "PATCH", memberPath) != 0 {
			t.Fatal("O silêncio mais longo não devia ser encurtado")
		}
		alert := body[alertBody](t, s, "POST", logPath)
		if got := alert.field("Silenciado até"); !strings.HasPrefix(got, fmt.Sprintf("<t:%d:f>\n", until.Unix())) {
			t.Errorf("O alerta devia mostrar o silêncio que já existia: %q", got)
		}
		if n := len(alert.Components[0].Components); n != 2 {
			t.Errorf("O alerta não devia poder retirar um silêncio que não é dele, há %d botões", n)
		}
	})

	for name, d := range map[string]time.Duration{"mais curto": time.Minute, "acabado": -time.Hour} {
		t.Run(name, func(t *testing.T) {
			f, s := newForbidden(t)
			respond(s, time.Now().Add(d))
			f.onMessage(s.GuildMessage(t, guildMessage("21", 60, "")))
			if count(s, "PATCH", memberPath) != 1 {
				t.Error("O membro devia ser silenciado")
			}
		})
	}
}

func TestForbiddenAlertLost(t *testing.T) {
	f, s := newForbidden(t)
	s.Respond("POST", logPath, 500, `{}`)
	f.onMessage(s.GuildMessage(t, guildMessage("21", 60, "")))
	s.Respond("POST", logPath, 200, `{}`)
	f.onMessage(s.GuildMessage(t, guildMessage("21", 61, "")))
	f.onMessage(s.GuildMessage(t, guildMessage("21", 62, "")))
	if n := count(s, "POST", logPath); n != 2 {
		t.Fatalf("Só a mensagem a seguir à falha devia voltar a alertar, houve %d tentativas", n)
	}
}

func TestForbiddenEvidence(t *testing.T) {
	for _, tt := range []struct {
		name, message string
		want          map[string]string
	}{
		{"anexos", `{"id": "60", "attachments": [{"filename": "nitro.png"}, {"filename": "a.exe"}]}`,
			map[string]string{"Anexos (2)": "```\nnitro.png\na.exe\n```", "Mensagem": "", "Tipo": ""}},
		{"autocolante", `{"id": "60", "sticker_items": [{"id": "1", "name": "Olá", "format_type": 1}]}`,
			map[string]string{"Autocolante": "```\nOlá\n```", "Mensagem": ""}},
		{"reencaminhada", `{"id": "60", "message_reference": {"type": 1}, "message_snapshots": [{"message": {"content": "burla", "attachments": [{"filename": "b.png"}]}}]}`,
			map[string]string{"Tipo": "Mensagem reencaminhada", "Mensagem": "```\nburla\n```", "Anexos (1)": "```\nb.png\n```"}},
		{"resposta", `{"id": "60", "content": "olá", "message_reference": {"message_id": "1"}}`,
			map[string]string{"Tipo": "", "Mensagem": "```\nolá\n```"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f, s := newForbidden(t)
			s.Respond("GET", forbiddenPath+"/60", 200, tt.message)
			f.onMessage(s.GuildMessage(t, guildMessage("21", 60, "")))
			alert := body[alertBody](t, s, "POST", logPath)
			for name, want := range tt.want {
				if got := alert.field(name); got != want {
					t.Errorf("%s: Esperado %q, Encontrado %q", name, want, got)
				}
			}
		})
	}
}
