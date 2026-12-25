package tests

import (
	"NEEI-DiscordBot/internal/commands"
	"NEEI-DiscordBot/internal/config"
	"NEEI-DiscordBot/internal/discordtest"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
)

// IDs e paths usados pelos castigos
const (
	testLogID   = "330000000000000000"
	testDMID    = "340000000000000000"
	testDMMsgID = "350000000000000000"
	banID       = "600000000000000000" // ID da interação do runCommand

	dmPath        = "/users/@me/channels"
	noticePath    = "/channels/" + testDMID + "/messages"
	noticeMsgPath = noticePath + "/" + testDMMsgID
	logPath       = "/channels/" + testLogID + "/messages"
	clickPath     = "/interactions/610000000000000000/token/callback"

	expired = "Este pedido expirou ou já foi respondido. Se o membro não foi banido, usa /ban novamente."
)

// moderationConfig autoriza o cargo do moderador e tem o canal de registo definido
func moderationConfig() *config.Config {
	return &config.Config{RoleDev: roleSupport, LogChannelID: testLogID}
}

// respondNotice faz com que o aviso por mensagem privada funcione
func respondNotice(s *discordtest.Server) {
	s.Respond(http.MethodPost, dmPath, http.StatusOK, fmt.Sprintf(`{"id": %q, "type": 1}`, testDMID))
	s.Respond(http.MethodPost, noticePath, http.StatusOK, fmt.Sprintf(`{"id": %q, "channel_id": %q}`, testDMMsgID, testDMID))
	s.Respond(http.MethodDelete, noticeMsgPath, http.StatusNoContent, "")
}

// respondMember define o cargo que o alvo tem no momento de confirmar
func respondMember(s *discordtest.Server, role string) {
	s.Respond(http.MethodGet, memberPath, http.StatusOK, fmt.Sprintf(`{"user": {"id": %q, "username": "alvo"}, "roles": [%q]}`, testTargetID, role))
}

// clickEvent cria o clique de alguém num botão
func clickEvent(t *testing.T, s *discordtest.Server, customID, userID, role string) *events.ComponentInteractionCreate {
	t.Helper()
	return s.Component(t, fmt.Sprintf(`{
		"id": "610000000000000000", "application_id": %q, "type": 3, "token": "token", "version": 1,
		"guild_id": %q, "channel_id": %q, "channel": {"id": %[3]q, "type": 0},
		"member": {"user": {"id": %q, "username": "moderador"}, "roles": [%q], "permissions": "0"},
		"message": {"id": "620000000000000000", "channel_id": %[3]q, "author": {"id": %[1]q, "username": "bot"}},
		"data": {"component_type": 2, "custom_id": %[6]q}
	}`, testAppID, testGuildID, testChannelID, userID, role, customID))
}

// press entrega um clique ao handler registado
func press(t *testing.T, e *events.ComponentInteractionCreate, cfg *config.Config) {
	t.Helper()
	handler, arg, ok := commands.FindComponent(e.Data.CustomID())
	if !ok {
		t.Fatalf("O botão %q não tem handler.", e.Data.CustomID())
	}
	handler(e, cfg, arg)
}

// click carrega num botão com o cargo do moderador por omissão
func click(t *testing.T, s *discordtest.Server, cfg *config.Config, customID string) {
	t.Helper()
	press(t, clickEvent(t, s, customID, testModID, roleSupport), cfg)
}

// punish executa um comando de moderação e, no /ban, confirma-o se for pedido
func punish(t *testing.T, s *discordtest.Server, p people, name string, options ...option) {
	t.Helper()
	cfg := moderationConfig()
	cfg.RoleDev = p.modRole
	runCommandAs(t, s, cfg, p, name, options...)

	if len(reply(t, s).Components) == 0 {
		return
	}
	if p.targetLeft {
		s.Respond(http.MethodGet, memberPath, http.StatusNotFound, `{"code": 10007, "message": "Unknown Member"}`)
	} else {
		respondMember(s, p.targetRole)
	}
	press(t, clickEvent(t, s, "ban_confirmar:"+banID, testModID, p.modRole), cfg)
}

// lastReply lê a última edição da resposta
func lastReply(t *testing.T, s *discordtest.Server) message {
	t.Helper()
	requests := s.Requests()
	slices.Reverse(requests)
	for _, r := range requests {
		if r.Method == http.MethodPatch && r.Path == replyPath {
			var m message
			if err := json.Unmarshal([]byte(r.Body), &m); err != nil {
				t.Fatal(err)
			}
			return m
		}
	}
	t.Fatal("O comando não teve resposta.")
	return message{}
}

// checkLastReply verifica o texto e a cor da última resposta
func checkLastReply(t *testing.T, s *discordtest.Server, color int, want string) {
	t.Helper()
	m := lastReply(t, s)
	if len(m.Embeds) != 1 || m.Embeds[0].Color != color || !strings.Contains(m.Embeds[0].Description, want) || len(m.Components) != 0 {
		t.Errorf("Resposta incorreta. Esperado: %q com a cor %#x, Encontrado: %+v", want, color, m)
	}
}

// clickResponses lê as respostas dadas aos cliques, por ordem
func clickResponses(t *testing.T, s *discordtest.Server) []message {
	t.Helper()
	var responses []message
	for _, r := range s.Requests() {
		if r.Path != clickPath {
			continue
		}
		var body struct {
			Data message `json:"data"`
		}
		if err := json.Unmarshal([]byte(r.Body), &body); err != nil {
			t.Fatal(err)
		}
		responses = append(responses, body.Data)
	}
	return responses
}

// checkClick verifica a resposta ao último clique
func checkClick(t *testing.T, s *discordtest.Server, want string) {
	t.Helper()
	responses := clickResponses(t, s)
	if len(responses) == 0 {
		t.Fatal("O clique não teve resposta.")
	}
	if text := responses[len(responses)-1].text(); text != want {
		t.Errorf("Resposta ao clique incorreta. Esperado: %q, Encontrado: %q", want, text)
	}
}

// checkBanned verifica se o alvo foi banido
func checkBanned(t *testing.T, s *discordtest.Server, want bool) {
	t.Helper()
	if _, done := s.Find(http.MethodPut, banPath); done != want {
		t.Errorf("Banido: %t, Esperado: %t", done, want)
	}
}

// checkReason verifica a razão enviada para o registo de auditoria
func checkReason(t *testing.T, s *discordtest.Server, method, path, want string) {
	t.Helper()
	r, ok := s.Find(method, path)
	if !ok {
		t.Fatalf("O pedido %s %s não foi feito.", method, path)
	}
	got, err := url.PathUnescape(r.Header.Get("X-Audit-Log-Reason"))
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("Razão incorreta. Esperado: %q, Encontrado: %q", want, got)
	}
}

// checkLog verifica o título e os campos publicados no canal de registo
func checkLog(t *testing.T, s *discordtest.Server, title string, fields map[string]string) {
	t.Helper()
	m := sentMessage(t, s, http.MethodPost, logPath)
	if len(m.Embeds) != 1 || m.Embeds[0].Title != title {
		t.Fatalf("Registo incorreto. Esperado: %q, Encontrado: %+v", title, m)
	}
	got := embedFields(m.Embeds[0])
	for name, want := range fields {
		if !strings.Contains(got[name], want) {
			t.Errorf("Campo %q incorreto. Esperado: %q, Encontrado: %q", name, want, got[name])
		}
	}
}

func embedFields(embed discord.Embed) map[string]string {
	fields := make(map[string]string)
	for _, field := range embed.Fields {
		fields[field.Name] = field.Value
	}
	return fields
}

// askBan executa o /ban até ao pedido de confirmação
func askBan(t *testing.T, s *discordtest.Server, extra ...option) {
	t.Helper()
	respondNotice(s)
	respondMember(s, roleMember)
	s.Respond(http.MethodPut, banPath, http.StatusNoContent, "")
	runCommand(t, s, moderationConfig(), "ban", append([]option{userOption("membro", testTargetID), stringOption("razao", "spam")}, extra...)...)
	checkBanned(t, s, false)
}

// TestBanConfirmation verifica o que é mostrado antes de banir
func TestBanConfirmation(t *testing.T) {
	s := discordtest.New(t)
	askBan(t, s, stringOption("apagar", "36h"))
	checkRequests(t, s, "GET "+guildPath, "GET "+botPath, "PATCH "+replyPath)

	m := reply(t, s)
	if len(m.Embeds) != 1 {
		t.Fatalf("Esperava um embed, Encontrado: %+v", m)
	}
	fields := embedFields(m.Embeds[0])
	for name, want := range map[string]string{
		"Membro":             "<@" + testTargetID + "> (`alvo`)",
		"Conta criada":       "<t:1539279689:D> (<t:1539279689:R>)",
		"Cargos":             "<@&" + roleMember + ">",
		"Razão":              "spam",
		"Mensagens a apagar": "Todas as enviadas no período de 1 dia e 12 horas antes do ban",
	} {
		if fields[name] != want {
			t.Errorf("Campo %q incorreto. Esperado: %q, Encontrado: %q", name, want, fields[name])
		}
	}

	if len(m.Components) != 1 || len(m.Components[0].Components) != 2 {
		t.Fatalf("Esperava dois botões, Encontrado: %+v", m.Components)
	}
	for i, want := range []string{"ban_confirmar:" + banID, "ban_cancelar:" + banID} {
		if got := m.Components[0].Components[i].CustomID; got != want {
			t.Errorf("Botão incorreto. Esperado: %q, Encontrado: %q", want, got)
		}
	}
	r, _ := s.Find(http.MethodPatch, replyPath)
	if !strings.Contains(r.Body, fmt.Sprintf(`"style":%d`, discord.ButtonStyleDanger)) {
		t.Errorf("O botão de confirmar devia ser vermelho: %s", r.Body)
	}
}

// TestBanConfirmationMember verifica o avatar, a data de entrada e que muitos cargos cabem no embed
func TestBanConfirmationMember(t *testing.T) {
	s := discordtest.New(t)
	s.Respond(http.MethodGet, guildPath, http.StatusOK, fmt.Sprintf(`{"id": %q, "owner_id": %q, "roles": [{"id": %q, "position": 1}]}`, testGuildID, testModID, roleBot))
	respondBot(s, roleBot)
	var roles []string
	for i := range 45 {
		roles = append(roles, fmt.Sprintf(`"%d"`, 1400000000000000000+i))
	}
	findCommand(t, "ban").Handler(s.SlashCommand(t, fmt.Sprintf(`{
		"id": "600000000000000000", "application_id": %q, "type": 2, "token": "token", "version": 1,
		"guild_id": %q, "channel_id": %q, "channel": {"id": %[3]q, "type": 0},
		"member": {"user": {"id": %q, "username": "moderador"}, "roles": [], "permissions": "0"},
		"data": {
			"id": "700000000000000000", "name": "ban", "type": 1,
			"options": [{"name": "membro", "type": 6, "value": %[5]q}, {"name": "razao", "type": 3, "value": "spam"}],
			"resolved": {
				"users": {%[5]q: {"id": %[5]q, "username": "alvo", "discriminator": "0"}},
				"members": {%[5]q: {"roles": [%[6]s], "permissions": "0", "joined_at": "2026-01-01T00:00:00Z"}}
			}
		}
	}`, testAppID, testGuildID, testChannelID, testModID, testTargetID, strings.Join(roles, ","))))

	embed := reply(t, s).Embeds[0]
	if embed.Thumbnail == nil || !strings.HasPrefix(embed.Thumbnail.URL, "https://cdn.discordapp.com/embed/avatars/") {
		t.Errorf("Avatar incorreto: %+v", embed.Thumbnail)
	}
	fields := embedFields(embed)
	if want := "<t:1767225600:D> (<t:1767225600:R>)"; fields["Entrou no servidor"] != want {
		t.Errorf("Entrada incorreta. Esperado: %q, Encontrado: %q", want, fields["Entrou no servidor"])
	}
	if got := fields["Cargos"]; len(got) > 1024 || !strings.HasSuffix(got, " e mais 15") {
		t.Errorf("Cargos incorretos (%d caracteres): %q", len(got), got)
	}
}

// TestBanConfirmationTargetLeft verifica o que é mostrado de quem já saiu
func TestBanConfirmationTargetLeft(t *testing.T) {
	s := discordtest.New(t)
	left := defaultPeople
	left.targetLeft = true
	runCommandAs(t, s, moderationConfig(), left, "ban", userOption("membro", testTargetID), stringOption("razao", "spam"))

	fields := embedFields(reply(t, s).Embeds[0])
	if got := fields["Entrou no servidor"]; got != "Já não está no servidor" {
		t.Errorf("Entrada incorreta: %q", got)
	}
	if _, ok := fields["Cargos"]; ok {
		t.Error("Quem saiu não tem cargos.")
	}
	if got := fields["Mensagens a apagar"]; got != "Nenhuma" {
		t.Errorf("Mensagens a apagar incorretas: %q", got)
	}
}

// TestBanConfirm verifica a ordem dos pedidos e que o pedido só pode ser usado uma vez
func TestBanConfirm(t *testing.T) {
	s := discordtest.New(t)
	askBan(t, s)
	click(t, s, moderationConfig(), "ban_confirmar:"+banID)

	checkRequests(t, s,
		"GET "+guildPath, "GET "+botPath, "PATCH "+replyPath, // pedido de confirmação
		"POST "+clickPath, "GET "+memberPath, "GET "+guildPath, "GET "+botPath, // verificações ao confirmar
		"POST "+dmPath, "POST "+noticePath, "PUT "+banPath, "POST "+logPath, "PATCH "+replyPath,
	)
	checkLastReply(t, s, commands.ColorSuccess, "**alvo** foi banido com sucesso.")

	click(t, s, moderationConfig(), "ban_confirmar:"+banID)
	checkClick(t, s, expired)
	click(t, s, moderationConfig(), "ban_cancelar:"+banID)
	checkClick(t, s, expired)
}

// TestBanDoubleClick verifica que dois cliques ao mesmo tempo só banem uma vez
func TestBanDoubleClick(t *testing.T) {
	s := discordtest.New(t)
	askBan(t, s)

	const clicks = 5
	var group sync.WaitGroup
	for range clicks {
		e := clickEvent(t, s, "ban_confirmar:"+banID, testModID, roleSupport)
		handler, arg, _ := commands.FindComponent(e.Data.CustomID())
		group.Go(func() { handler(e, moderationConfig(), arg) })
	}
	group.Wait()

	bans := 0
	for _, r := range s.Requests() {
		if r.Method == http.MethodPut && r.Path == banPath {
			bans++
		}
	}
	if bans != 1 {
		t.Errorf("Esperado 1 ban, Encontrado: %d", bans)
	}
	refused := 0
	for _, m := range clickResponses(t, s) {
		if m.text() == expired {
			refused++
		}
	}
	if refused != clicks-1 {
		t.Errorf("Esperadas %d recusas, Encontrado: %d", clicks-1, refused)
	}
}

func TestBanCancel(t *testing.T) {
	s := discordtest.New(t)
	askBan(t, s)
	click(t, s, moderationConfig(), "ban_cancelar:"+banID)
	checkClick(t, s, "Ban cancelado. O membro não foi banido.")

	click(t, s, moderationConfig(), "ban_confirmar:"+banID)
	checkClick(t, s, expired)
	checkBanned(t, s, false)
}

// TestBanExpired verifica os botões de pedidos que já não existem, como depois de o bot reiniciar
func TestBanExpired(t *testing.T) {
	for _, customID := range []string{"ban_confirmar:1", "ban_cancelar:1", "ban_confirmar", "ban_confirmar:abc"} {
		t.Run(customID, func(t *testing.T) {
			s := discordtest.New(t)
			click(t, s, moderationConfig(), customID)
			checkRequests(t, s, "POST "+clickPath)
			checkClick(t, s, expired)
		})
	}
}

// TestBanOtherPerson verifica que só quem pediu o ban lhe responde, e que o pedido não se perde
func TestBanOtherPerson(t *testing.T) {
	s := discordtest.New(t)
	askBan(t, s)
	for _, customID := range []string{"ban_confirmar:" + banID, "ban_cancelar:" + banID} {
		press(t, clickEvent(t, s, customID, "410000000000000000", roleSupport), moderationConfig())
		checkClick(t, s, "Só quem pediu este ban lhe pode responder.")
	}
	checkBanned(t, s, false)

	click(t, s, moderationConfig(), "ban_confirmar:"+banID)
	checkBanned(t, s, true)
}

// TestBanChangedBeforeConfirm verifica que os cargos são lidos outra vez ao confirmar
func TestBanChangedBeforeConfirm(t *testing.T) {
	t.Run("moderador perdeu o cargo", func(t *testing.T) {
		s := discordtest.New(t)
		askBan(t, s)
		press(t, clickEvent(t, s, "ban_confirmar:"+banID, testModID, roleMember), moderationConfig())
		checkClick(t, s, "Acesso restrito aos cargos autorizados.")
		checkBanned(t, s, false)
	})

	t.Run("alvo subiu de cargo", func(t *testing.T) {
		s := discordtest.New(t)
		askBan(t, s)
		respondMember(s, roleBoard)
		click(t, s, moderationConfig(), "ban_confirmar:"+banID)
		checkLastReply(t, s, commands.ColorWarning, "Não podes fazer isto a um membro com um cargo igual ou superior ao teu.")
		checkBanned(t, s, false)
	})

	t.Run("alvo saiu", func(t *testing.T) {
		s := discordtest.New(t)
		askBan(t, s)
		s.Respond(http.MethodGet, memberPath, http.StatusNotFound, `{"code": 10007, "message": "Unknown Member"}`)
		click(t, s, moderationConfig(), "ban_confirmar:"+banID)
		checkLastReply(t, s, commands.ColorSuccess, "**alvo** foi banido com sucesso.")
		checkBanned(t, s, true)
	})

	t.Run("cargos do alvo desconhecidos", func(t *testing.T) {
		s := discordtest.New(t)
		askBan(t, s)
		s.Respond(http.MethodGet, memberPath, http.StatusForbidden, "{}")
		click(t, s, moderationConfig(), "ban_confirmar:"+banID)
		checkLastReply(t, s, commands.ColorError, "O membro não foi banido, usa /ban novamente.")
		checkBanned(t, s, false)
	})

	t.Run("clique sem resposta", func(t *testing.T) {
		s := discordtest.New(t)
		askBan(t, s)
		s.Respond(http.MethodPost, clickPath, http.StatusNotFound, "{}")
		click(t, s, moderationConfig(), "ban_confirmar:"+banID)
		checkBanned(t, s, false)
	})
}

// TestPunishmentNotice verifica o aviso, o registo e a razão da auditoria, e que o aviso é apagado se o castigo falhar
func TestPunishmentNotice(t *testing.T) {
	for _, tt := range []struct{ name, method, path, notice, title string }{
		{"kick", http.MethodDelete, memberPath, "Foste expulso do servidor do NEEI.", "👢 Membro expulso"},
		{"ban", http.MethodPut, banPath, "Foste banido do servidor do NEEI.", "🔨 Membro banido"},
	} {
		options := []option{userOption("membro", testTargetID), stringOption("razao", " spam não ")}

		t.Run(tt.name+" com sucesso", func(t *testing.T) {
			s := discordtest.New(t)
			respondNotice(s)
			s.Respond(tt.method, tt.path, http.StatusNoContent, "")
			punish(t, s, defaultPeople, tt.name, options...)

			if notice := sentMessage(t, s, http.MethodPost, noticePath).text(); !strings.HasPrefix(notice, tt.notice) || !strings.Contains(notice, "**Razão:** spam não") {
				t.Errorf("Aviso incorreto: %q", notice)
			}
			checkOrder(t, s, "POST "+noticePath, tt.method+" "+tt.path, "POST "+logPath)
			if _, deleted := s.Find(http.MethodDelete, noticeMsgPath); deleted {
				t.Error("O aviso não devia ter sido apagado.")
			}
			checkReason(t, s, tt.method, tt.path, "@moderador: spam não")
			checkLog(t, s, tt.title, map[string]string{
				"Membro": "<@" + testTargetID + "> (alvo)", "Moderador": "<@" + testModID + ">", "Razão": "spam não",
			})
		})

		t.Run(tt.name+" com erro", func(t *testing.T) {
			s := discordtest.New(t)
			respondNotice(s)
			s.Respond(tt.method, tt.path, http.StatusForbidden, `{"code": 50013, "message": "Missing Permissions"}`)
			punish(t, s, defaultPeople, tt.name, options...)

			checkOrder(t, s, "POST "+noticePath, tt.method+" "+tt.path, "DELETE "+noticeMsgPath)
			if _, logged := s.Find(http.MethodPost, logPath); logged {
				t.Error("Um castigo que falhou não devia ser registado.")
			}
			checkLastReply(t, s, commands.ColorError, "O bot não tem permissão para isto.")
		})
	}
}

// checkOrder verifica que estes pedidos foram feitos por esta ordem, com outros pelo meio
func checkOrder(t *testing.T, s *discordtest.Server, want ...string) {
	t.Helper()
	next := 0
	for _, r := range s.Requests() {
		if next < len(want) && r.Method+" "+r.Path == want[next] {
			next++
		}
	}
	if next < len(want) {
		t.Errorf("Pedido em falta ou fora de ordem: %q, em %+v", want[next], s.Requests())
	}
}

// TestRegisterCommandGuildOnly verifica que nenhum comando aparece nas mensagens privadas
func TestRegisterCommandGuildOnly(t *testing.T) {
	oldMap, oldList := commands.CommandMap, commands.ComandosApresentar
	t.Cleanup(func() { commands.CommandMap, commands.ComandosApresentar = oldMap, oldList })
	commands.CommandMap, commands.ComandosApresentar = map[string]commands.BotCommand{}, nil

	commands.InitCommands(moderationConfig())
	if len(commands.ComandosApresentar) != len(commands.ComandosLista) {
		t.Fatalf("Só foram registados %d de %d comandos.", len(commands.ComandosApresentar), len(commands.ComandosLista))
	}
	for _, definition := range commands.ComandosApresentar {
		body, err := json.Marshal(definition)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(body), `"contexts":[0]`) {
			t.Errorf("O comando %q devia ser só do servidor: %s", definition.Name, body)
		}
	}
}
