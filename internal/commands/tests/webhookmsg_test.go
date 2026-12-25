package tests

import (
	"NEEI-DiscordBot/internal/commands"
	"NEEI-DiscordBot/internal/config"
	"NEEI-DiscordBot/internal/discordtest"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/disgoorg/disgo/discord"
)

func TestWebhookmsgCommand(t *testing.T) {
	// Criamos uma config dummy
	mockConfig := &config.Config{
		RoleDev:         "roledev",
		RoleDirecao:     "roledirecao",
		RolePresiDeptec: "rolepresideptec",
	}

	// Buscamos o comando
	var commandFound commands.BotCommand
	found := false

	// Iteramos sobre os comandos
	for _, cmdConfig := range commands.ComandosLista {
		cmd := cmdConfig(mockConfig)
		if cmd.Definition.Name == "webhookmsg" {
			commandFound = cmd
			found = true
			break
		}
	}

	// Verifica se o comando foi encontrado
	if !found {
		t.Fatal("O comando 'webhookmsg' não foi encontrado.")
	}

	// Verifica a Descrição
	if commandFound.Definition.Description != "Envia uma secção de links úteis para um canal específico" {
		t.Fatalf("Descrição incorreta: %s", commandFound.Definition.Description)
	}

	// Verifica se o Handler existe
	if commandFound.Handler == nil {
		t.Fatal("O handler do comando é nulo.")
	}

	// Verifica as roles requeridas
	expectedRole := []string{"roledev", "roledirecao", "rolepresideptec"}
	if len(commandFound.RequiredRoles) != len(expectedRole) {
		t.Fatalf("Devia ter %d roles requeridas, mas tem: %d", len(expectedRole), len(commandFound.RequiredRoles))
	}
	for i, role := range commandFound.RequiredRoles {
		if role != expectedRole[i] {
			t.Fatalf("Role incorreta. Esperado: %s, Encontrado: %s", expectedRole[i], role)
		}
	}

	// Verifica o número de opções
	if len(commandFound.Definition.Options) != 2 {
		t.Fatalf("Devia ter 2 opções, mas tem: %d", len(commandFound.Definition.Options))
	}

	// Verifica a primeira opção
	opt1, ok := commandFound.Definition.Options[0].(discord.ApplicationCommandOptionString)
	if !ok {
		t.Fatalf("Tipo de opção incorreto. Esperado: String, Encontrado %T", commandFound.Definition.Options[0])
	}
	if opt1.Name != "secao" {
		t.Fatalf("Primeira opção devia ser 'secao', mas é: %s", opt1.Name)
	}

	// Verifica a segunda opção
	opt2, ok := commandFound.Definition.Options[1].(discord.ApplicationCommandOptionChannel)
	if !ok {
		t.Fatalf("Tipo de opção incorreto. Esperado: Channel, Encontrado %T", commandFound.Definition.Options[1])
	}
	if opt2.Name != "canal" {
		t.Fatalf("Segunda opção devia ser 'canal', mas é: %s", opt2.Name)
	}

	// Verifica o número de choices da primeira opção
	if len(opt1.Choices) != 4 {
		t.Fatalf("Devia ter 4 choices, mas tem: %d", len(opt1.Choices))
	}

	// Verifica o cooldown
	if commandFound.Cooldown != 5*time.Second {
		t.Fatalf("O cooldown devia ser 5s, mas é: %s", commandFound.Cooldown)
	}
}

// TestWebhookLinkSections verifica se as secções de links estão corretamente definidas e têm os campos necessários
func TestWebhookLinkSections(t *testing.T) {
	expectedSections := []string{"links-uteis", "drives-resumos", "genericos", "redes-sociais"}

	// Verifica se todas as secções esperadas estão presentes e têm título e descrição
	for _, key := range expectedSections {
		section, ok := commands.SectionMeta[key]
		if !ok {
			t.Fatalf("Secção '%s' não encontrada no SectionMeta.", key)
		}
		if section.Title == "" {
			t.Fatalf("Secção '%s' não tem título.", key)
		}
		if section.Description == "" {
			t.Fatalf("Secção '%s' não tem descrição.", key)
		}
		// Links não são verificados aqui pois vêm dinamicamente do canal Discord
	}
}

// TestWebhookmsgHandler verifica se a secção é enviada para o canal escolhido
func TestWebhookmsgHandler(t *testing.T) {
	const linksPath = "/channels/" + testLinksID + "/messages"
	const destPath = "/channels/" + testDestID + "/messages"

	tests := []struct {
		name     string
		secao    string
		wantSent bool
		wantMsg  string
	}{
		{"sucesso", "links-uteis", true, "✅ Secção **Links Úteis** enviada com sucesso em <#" + testDestID + ">!"},
		{"secção em falta", "genericos", false, "❌ Secção `genericos` não encontrada."},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := discordtest.New(t)
			respondLinks(t, s, "SECCAO: links-uteis\nNome | https://x")

			runCommand(t, s, &config.Config{LinksChannelID: testLinksID}, "webhookmsg",
				stringOption("secao", tt.secao), channelOption("canal", testDestID))

			if content := reply(t, s).Content; !strings.HasPrefix(content, tt.wantMsg) {
				t.Errorf("Resposta incorreta. Esperado: %q, Encontrado: %q", tt.wantMsg, content)
			}
			if !tt.wantSent {
				checkRequests(t, s, "GET "+linksPath, "PATCH "+replyPath)
				return
			}
			checkRequests(t, s, "GET "+linksPath, "POST "+destPath, "PATCH "+replyPath)

			// Verifica o embed enviado
			m := sentMessage(t, s, http.MethodPost, destPath)
			if len(m.Embeds) != 1 {
				t.Fatalf("Esperava um embed, mas encontrou %d", len(m.Embeds))
			}
			embed := m.Embeds[0]
			if embed.Title != "Links Úteis" {
				t.Errorf("Título incorreto. Esperado: 'Links Úteis', Encontrado: '%s'", embed.Title)
			}
			if len(embed.Fields) != 0 || !strings.HasSuffix(embed.Description, "\n\n[Nome](https://x)\n") {
				t.Errorf("Links incorretos: %q", embed.Description)
			}
		})
	}
}

// TestEmbedDescriptionLimit verifica que uma secção com muitos links cabe sempre num embed
func TestEmbedDescriptionLimit(t *testing.T) {
	section := commands.SectionMeta["drives-resumos"]
	link := commands.LinkItem{Name: "Programação I", URL: "https://drive.google.com/drive/folders/" + strings.Repeat("a", 33)}

	// 14 links do Drive já não cabiam num campo do embed
	for range 14 {
		section.Links = append(section.Links, link)
	}
	if text := section.EmbedDescription(); strings.Count(text, link.URL) != 14 {
		t.Fatalf("Deviam caber os 14 links: %q", text)
	}

	for range 86 {
		section.Links = append(section.Links, link)
	}
	text := section.EmbedDescription()
	shown := strings.Count(text, link.URL)
	if len(text) > 4096 || shown < 30 || !strings.HasSuffix(text, fmt.Sprintf("… e mais %d links.", 100-shown)) {
		t.Fatalf("Descrição incorreta, com %d bytes e %d links: %q", len(text), shown, text[len(text)-80:])
	}
}
