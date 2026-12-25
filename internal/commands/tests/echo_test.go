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
	expectedDesc := "Publica uma mensagem ou um anúncio em nome do bot"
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

	// Verifica a obrigatoriedade e o limite das mensagens do Discord
	if opt.Required || opt.MaxLength == nil || *opt.MaxLength != 2000 {
		t.Fatalf("A opção 'texto' deve ser opcional e ter até 2000 caracteres. Encontrado: %+v", opt)
	}

	// Sem texto abre um formulário, por isso o bot não pode confirmar a interação antes do handler
	if !commandFound.OpensModal {
		t.Fatal("O comando devia ter OpensModal.")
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
			checkRequests(t, s, "POST "+callbackPath, "POST "+channelPath, "PATCH "+replyPath)
			if r, _ := s.Find(http.MethodPost, callbackPath); !strings.Contains(r.Body, `"type":5`) || !strings.Contains(r.Body, `"flags":64`) {
				t.Errorf("A interação devia ser confirmada com um ephemeral: %s", r.Body)
			}

			if content := sentMessage(t, s, http.MethodPost, channelPath).Content; content != "Olá a todos!" {
				t.Errorf("Mensagem incorreta. Esperado: %q, Encontrado: %q", "Olá a todos!", content)
			}
			if content := reply(t, s).text(); content != tt.wantMsg {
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

// TestEchoModal verifica o formulário aberto quando o texto não é indicado
func TestEchoModal(t *testing.T) {
	s := discordtest.New(t)
	runCommand(t, s, &config.Config{}, "echo")
	checkRequests(t, s, "POST "+callbackPath)

	m := openedModal(t, s)
	if m.CustomID != "echoModal" || len(m.Components) != 3 {
		t.Fatalf("Formulário incorreto: %+v", m)
	}
	title, text, color := m.Components[0].Component, m.Components[1].Component, m.Components[2].Component
	if title.CustomID != "title" || title.Required || title.MaxLength != 256 {
		t.Errorf("Campo do título incorreto: %+v", title)
	}
	if text.CustomID != "text" || !text.Required || text.MaxLength != 4000 || text.Style != int(discord.TextInputStyleParagraph) {
		t.Errorf("Campo do texto incorreto: %+v", text)
	}
	if color.CustomID != "color" || color.Required || color.Type != discord.ComponentTypeColorPicker {
		t.Errorf("Campo da cor incorreto: %+v", color)
	}
}

func TestEchoPreview(t *testing.T) {
	for _, tt := range []struct {
		name, title, color string
		want               int
	}{
		{"com título e cor", "Aviso", "3447003", 3447003},
		{"sem título nem cor", "", "null", commands.ColorDefault},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := discordtest.New(t)
			submitModal(t, s, &config.Config{}, roleSupport, "echoModal",
				textField("title", tt.title), textField("text", "Olá a todos!"),
				`{"type": 28, "id": 9, "custom_id": "color", "value": `+tt.color+`}`)
			checkRequests(t, s, "POST "+callbackPath)

			m := callbackMessage(t, s)
			if m.Type != 4 || m.Data.Flags != 64 || len(m.Data.Embeds) != 1 {
				t.Fatalf("Pré-visualização incorreta: %+v", m)
			}
			if e := m.Data.Embeds[0]; e.Title != tt.title || e.Description != "Olá a todos!" || e.Color != tt.want {
				t.Errorf("Embed incorreto: %+v", e)
			}
			buttons := m.Data.Components[0].Components
			if len(buttons) != 2 || buttons[0].CustomID != "echoPublish" || buttons[0].Label != "Publicar" || buttons[1].CustomID != "cancel" {
				t.Errorf("Botões incorretos: %+v", buttons)
			}
		})
	}
}

func TestEchoPublish(t *testing.T) {
	const channelPath = "/channels/" + testChannelID + "/messages"
	const preview = `[{"type": "rich", "title": "Aviso", "description": "Olá a todos!", "color": 3447003}]`
	cfg := &config.Config{RoleVicePresiDeptec: roleSupport}

	t.Run("sucesso", func(t *testing.T) {
		s := discordtest.New(t)
		pressButton(t, s, cfg, roleSupport, "echoPublish", preview)
		checkRequests(t, s, "POST "+callbackPath, "POST "+channelPath, "PATCH "+replyPath)

		// Sem botões, um segundo clique não publica outra vez
		if r, _ := s.Find(http.MethodPost, callbackPath); !strings.Contains(r.Body, `"type":7`) || !strings.Contains(r.Body, `"components":[]`) {
			t.Errorf("Os botões deviam desaparecer antes de publicar: %s", r.Body)
		}
		m := sentMessage(t, s, http.MethodPost, channelPath)
		if len(m.Embeds) != 1 || m.Embeds[0].Title != "Aviso" || m.Embeds[0].Description != "Olá a todos!" || m.Embeds[0].Color != 3447003 {
			t.Errorf("Anúncio incorreto: %+v", m.Embeds)
		}
		if msg := sentMessage(t, s, http.MethodPatch, replyPath).text(); msg != "Anúncio publicado com sucesso." {
			t.Errorf("Resposta incorreta: %q", msg)
		}
	})

	t.Run("recusado pelo Discord mantém o texto", func(t *testing.T) {
		s := discordtest.New(t)
		s.Respond(http.MethodPost, channelPath, http.StatusForbidden, "{}")
		pressButton(t, s, cfg, roleSupport, "echoPublish", preview)

		m := sentMessage(t, s, http.MethodPatch, replyPath)
		if !strings.Contains(m.Content, "Não consegui publicar") || m.Embeds != nil || len(m.Components) != 1 {
			t.Errorf("Devia avisar, manter o embed e devolver os botões: %+v", m)
		}
	})

	t.Run("sem o cargo", func(t *testing.T) {
		s := discordtest.New(t)
		pressButton(t, s, cfg, roleMember, "echoPublish", preview)
		checkRefused(t, s)
	})

	t.Run("sem pré-visualização", func(t *testing.T) {
		s := discordtest.New(t)
		pressButton(t, s, cfg, roleSupport, "echoPublish", "[]")
		checkRequests(t, s, "POST "+callbackPath)
	})
}
