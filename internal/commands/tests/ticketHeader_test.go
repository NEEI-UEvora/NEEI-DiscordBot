package tests

import (
	"NEEI-DiscordBot/internal/commands"
	"NEEI-DiscordBot/internal/config"
	"NEEI-DiscordBot/internal/discordtest"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/disgoorg/disgo/discord"
)

func TestTicketHeaderCommand(t *testing.T) {
	// Criamos uma config dummy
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
		if cmd.Definition.Name == "ticketheader" {
			commandFound = cmd
			found = true
			break
		}
	}

	// Verifica se o comando foi encontrado
	if !found {
		t.Fatal("O comando 'ticketheader' não foi encontrado.")
	}

	// Verifica a Descrição
	expectedDesc := "Cria a mensagem que contém o botão para criar um ticket."
	if commandFound.Definition.Description != expectedDesc {
		t.Fatalf("Descrição incorreta do comando 'ticketheader'. Esperado: %s, Encontrado: %s ", expectedDesc, commandFound.Definition.Description)
	}

	// Verifica o numero de opções
	if len(commandFound.Definition.Options) != 0 {
		t.Fatalf("Esperava zero opções no comando ticketheader, mas encontrou %d", len(commandFound.Definition.Options))
	}

	// Verifica se o Handler existe
	if commandFound.Handler == nil {
		t.Fatal("O Handler do comando é nulo.")
	}

	// Verifica o cooldown
	if commandFound.Cooldown != 5*time.Second {
		t.Fatalf("O cooldown devia ser 5 segundos, mas é: %s ", commandFound.Cooldown)
	}

	// Um formulário não pode ser aberto depois de confirmar a interação
	if !commandFound.OpensModal {
		t.Fatal("O comando devia ter OpensModal.")
	}

	// Verifica as roles requeridas
	expectedRole := []string{"roledev", "roledirecao", "rolepresiape", "rolepresideptec"}
	if len(commandFound.RequiredRoles) != len(expectedRole) {
		t.Fatalf("Número de roles incorretos. Esperado: %d, Encontrado: %d", len(expectedRole), len(commandFound.RequiredRoles))
	}
	for i, role := range commandFound.RequiredRoles {
		if role != expectedRole[i] {
			t.Fatalf("Role incorreta. Esperado: %s, Encontrado: %s", expectedRole[i], role)
		}
	}

}

// TestTicketHeaderHandler verifica que o comando abre o formulário já preenchido
func TestTicketHeaderHandler(t *testing.T) {
	s := discordtest.New(t)
	runCommand(t, s, &config.Config{}, "ticketheader")
	checkRequests(t, s, "POST "+callbackPath)

	m := openedModal(t, s)
	if m.CustomID != "ticketHeaderModal" || len(m.Components) != 2 {
		t.Fatalf("Formulário incorreto: %+v", m)
	}
	title, text := m.Components[0].Component, m.Components[1].Component
	if title.CustomID != "title" || title.Value != "Criar Ticket" || !title.Required || title.MaxLength != 256 {
		t.Errorf("Campo do título incorreto: %+v", title)
	}
	if text.CustomID != "text" || !strings.Contains(text.Value, "Clica no botão abaixo") || !text.Required || text.MaxLength != 4000 {
		t.Errorf("Campo do texto incorreto: %+v", text)
	}
}

// TestTicketHeaderSubmit verifica o embed e o botão enviados para o canal
func TestTicketHeaderSubmit(t *testing.T) {
	const channelPath = "/channels/" + testChannelID + "/messages"
	cfg := &config.Config{RolePresiApe: roleSupport}

	tests := []struct {
		name    string
		status  int // resposta do Discord à mensagem
		wantMsg string
	}{
		{"sucesso", http.StatusOK, "Header criado com sucesso!"},
		{"recusado pelo Discord", http.StatusForbidden, "❌ Erro ao criar o header."},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := discordtest.New(t)
			s.Respond(http.MethodPost, channelPath, tt.status, "{}")

			submitModal(t, s, cfg, roleSupport, "ticketHeaderModal", textField("title", "Apoio"), textField("text", "Fala connosco"))
			checkRequests(t, s, "POST "+callbackPath, "POST "+channelPath, "PATCH "+replyPath)

			m := sentMessage(t, s, http.MethodPost, channelPath)
			if len(m.Embeds) != 1 || m.Embeds[0].Title != "Apoio" || m.Embeds[0].Description != "Fala connosco" {
				t.Errorf("Embed incorreto: %+v", m.Embeds)
			}
			if len(m.Components) != 1 || len(m.Components[0].Components) != 1 {
				t.Fatalf("Esperava uma linha com um botão, mas encontrou: %+v", m.Components)
			}
			button := m.Components[0].Components[0]
			if button.Type != discord.ComponentTypeButton || button.Label != "Criar Ticket" || button.CustomID != "ticketCreateButton" {
				t.Errorf("Botão incorreto: %+v", button)
			}

			if content := sentMessage(t, s, http.MethodPatch, replyPath).text(); content != tt.wantMsg {
				t.Errorf("Resposta incorreta. Esperado: %q, Encontrado: %q", tt.wantMsg, content)
			}
		})
	}

	t.Run("sem o cargo", func(t *testing.T) {
		s := discordtest.New(t)
		submitModal(t, s, cfg, roleMember, "ticketHeaderModal", textField("title", "Apoio"), textField("text", "Fala connosco"))
		checkRefused(t, s)
	})
}
