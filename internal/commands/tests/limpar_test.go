package tests

import (
	"NEEI-DiscordBot/internal/commands"
	"NEEI-DiscordBot/internal/config"
	"NEEI-DiscordBot/internal/discordtest"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/snowflake/v2"
)

const (
	channelMessagesPath = "/channels/" + testChannelID + "/messages"
	bulkDeletePath      = channelMessagesPath + "/bulk-delete"
	day                 = 24 * time.Hour
)

func TestCommandLimpar(t *testing.T) {
	cfg := &config.Config{RoleDev: "roledev", RoleDirecao: "roledirecao", RolePresiDeptec: "rolepresideptec", RoleApoio: "roleapoio"}

	for _, newCommand := range commands.ComandosLista {
		cmd := newCommand(cfg)
		if cmd.Definition.Name != "limpar" {
			continue
		}

		if want := []string{"roledev", "roledirecao", "rolepresideptec", "roleapoio"}; !slices.Equal(cmd.RequiredRoles, want) {
			t.Errorf("Cargos incorretos. Esperado: %v, Encontrado: %v", want, cmd.RequiredRoles)
		}
		if !cmd.Ephemeral {
			t.Error("A resposta só devia ser visível para quem usou o comando.")
		}
		if len(cmd.Definition.Options) != 1 {
			t.Fatalf("Esperava uma opção, Encontrado: %d", len(cmd.Definition.Options))
		}
		opt, ok := cmd.Definition.Options[0].(discord.ApplicationCommandOptionInt)
		if !ok || opt.Name != "quantidade" || !opt.Required {
			t.Fatalf("Opção incorreta: %+v", cmd.Definition.Options[0])
		}
		if opt.MinValue == nil || *opt.MinValue != 1 || opt.MaxValue == nil || *opt.MaxValue != 100 {
			t.Errorf("A quantidade devia estar entre 1 e 100, Encontrado: %+v", opt)
		}
		return
	}
	t.Fatal("O comando 'limpar' não foi encontrado.")
}

// aged é uma mensagem de teste enviada há algum tempo
type aged struct {
	age  time.Duration
	kind discord.MessageType
}

// respondMessages define as mensagens do canal e devolve os seus IDs
func respondMessages(t *testing.T, s *discordtest.Server, messages []aged) []string {
	t.Helper()
	ids := []string{}
	list := []map[string]any{}
	for i, m := range messages {
		id := (snowflake.New(time.Now().Add(-m.age)) + snowflake.ID(i)).String()
		ids = append(ids, id)
		list = append(list, map[string]any{"id": id, "channel_id": testChannelID, "type": m.kind})
	}
	body, err := json.Marshal(list)
	if err != nil {
		t.Fatal(err)
	}
	s.Respond(http.MethodGet, channelMessagesPath, http.StatusOK, string(body))
	return ids
}

func TestLimparHandler(t *testing.T) {
	const tooOldNote = "As que têm mais de 14 dias ficaram"
	normal, undeletable := discord.MessageTypeDefault, discord.MessageTypeThreadStarterMessage

	tests := []struct {
		name     string
		messages []aged
		want     []int // índices das mensagens apagadas
		color    int
		msg      string
	}{
		{"várias", []aged{{0, normal}, {time.Hour, normal}, {13 * day, normal}}, []int{0, 1, 2}, commands.ColorSuccess, "Foram apagadas 3 mensagens."},
		{"só uma", []aged{{0, normal}}, []int{0}, commands.ColorSuccess, "Foi apagada 1 mensagem."},
		{"salta as antigas", []aged{{0, normal}, {day, normal}, {14*day + time.Second, normal}}, []int{0, 1}, commands.ColorSuccess, tooOldNote},
		{"sobra uma recente", []aged{{0, normal}, {15 * day, normal}}, []int{0}, commands.ColorSuccess, tooOldNote},
		{"quase com 14 dias", []aged{{0, normal}, {day, normal}, {14*day - 10*time.Second, normal}}, []int{0, 1}, commands.ColorSuccess, tooOldNote},
		{"todas antigas", []aged{{15 * day, normal}, {16 * day, normal}}, nil, commands.ColorWarning, "mais de 14 dias"},
		{"salta as que não se apagam", []aged{{0, normal}, {time.Hour, normal}, {day, undeletable}}, []int{0, 1}, commands.ColorSuccess, "Foram apagadas 2 mensagens."},
		{"nenhuma se apaga", []aged{{day, undeletable}}, nil, commands.ColorWarning, "O Discord não permite apagar estas mensagens."},
		{"canal vazio", nil, nil, commands.ColorWarning, "Não encontrei mensagens para apagar."},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := discordtest.New(t)
			ids := respondMessages(t, s, tt.messages)
			s.Respond(http.MethodPost, bulkDeletePath, http.StatusNoContent, "")
			if len(ids) > 0 {
				s.Respond(http.MethodDelete, channelMessagesPath+"/"+ids[0], http.StatusNoContent, "")
			}

			runCommand(t, s, moderationConfig(), "limpar", intOption("quantidade", 20))
			checkLastReply(t, s, tt.color, tt.msg)

			switch len(tt.want) {
			case 0:
				checkRequests(t, s, "GET "+channelMessagesPath, "PATCH "+replyPath)
				return
			case 1:
				path := channelMessagesPath + "/" + ids[tt.want[0]]
				checkRequests(t, s, "GET "+channelMessagesPath, "DELETE "+path, "PATCH "+replyPath, "POST "+logPath)
				checkReason(t, s, http.MethodDelete, path, "@moderador: /limpar")
			default:
				checkRequests(t, s, "GET "+channelMessagesPath, "POST "+bulkDeletePath, "PATCH "+replyPath, "POST "+logPath)
				checkReason(t, s, http.MethodPost, bulkDeletePath, "@moderador: /limpar")
				r, _ := s.Find(http.MethodPost, bulkDeletePath)
				var body struct{ Messages []string }
				if err := json.Unmarshal([]byte(r.Body), &body); err != nil {
					t.Fatal(err)
				}
				var want []string
				for _, i := range tt.want {
					want = append(want, ids[i])
				}
				if !slices.Equal(body.Messages, want) {
					t.Errorf("Mensagens apagadas incorretas. Esperado: %v, Encontrado: %v", want, body.Messages)
				}
			}

			// O registo diz onde, quem e quantas
			checkLog(t, s, "🧹 Mensagens apagadas", map[string]string{
				"Canal": "<#" + testChannelID + ">", "Moderador": "<@" + testModID + ">", "Quantidade": strconv.Itoa(len(tt.want)),
			})
		})
	}
}

// TestLimparQuery verifica que só são pedidas as mensagens anteriores ao comando, e não mais do que as indicadas
func TestLimparQuery(t *testing.T) {
	s := discordtest.New(t)
	respondMessages(t, s, nil)
	runCommand(t, s, moderationConfig(), "limpar", intOption("quantidade", 20))

	r, _ := s.Find(http.MethodGet, channelMessagesPath)
	if r.Query.Get("limit") != "20" || r.Query.Get("before") != "600000000000000000" {
		t.Errorf("Pedido incorreto: %v", r.Query)
	}
}

func TestLimparErrors(t *testing.T) {
	const forbidden = `{"code": 50013, "message": "Missing Permissions"}`
	recentMessages := []aged{{0, 0}, {time.Hour, 0}}

	for _, tt := range []struct {
		name, method, path string
		messages           []aged
		status             int
		body               string
		color              int
		want               string
	}{
		{"sem acesso ao canal", http.MethodGet, channelMessagesPath, recentMessages, http.StatusForbidden, `{"code": 50001, "message": "Missing Access"}`, commands.ColorError, "gerir mensagens"},
		{"sem permissão para apagar", http.MethodPost, bulkDeletePath, recentMessages, http.StatusForbidden, forbidden, commands.ColorError, "gerir mensagens"},
		{"outro erro", http.MethodPost, bulkDeletePath, recentMessages, http.StatusBadRequest, "{}", commands.ColorError, "ERRO: Falha ao apagar as mensagens."},
		{"já apagada por outra pessoa", http.MethodDelete, "", recentMessages[:1], http.StatusNotFound, `{"code": 10008, "message": "Unknown Message"}`, commands.ColorSuccess, "Foi apagada 1 mensagem."},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := discordtest.New(t)
			ids := respondMessages(t, s, tt.messages)
			path := tt.path
			if path == "" {
				path = channelMessagesPath + "/" + ids[0]
			}
			s.Respond(tt.method, path, tt.status, tt.body)

			runCommand(t, s, moderationConfig(), "limpar", intOption("quantidade", 2))
			checkLastReply(t, s, tt.color, tt.want)
			if _, logged := s.Find(http.MethodPost, logPath); logged != (tt.color == commands.ColorSuccess) {
				t.Errorf("Só o que foi apagado devia ir para o registo. Registado: %t", logged)
			}
		})
	}
}
