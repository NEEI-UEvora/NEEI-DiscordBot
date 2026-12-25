package tests

import (
	"NEEI-DiscordBot/internal/commands"
	"NEEI-DiscordBot/internal/config"
	"NEEI-DiscordBot/internal/discordtest"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/disgoorg/disgo/discord"
)

func TestPublishLinksCommand(t *testing.T) {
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
		if cmd.Definition.Name == "publicar-links" {
			commandFound = cmd
			found = true
			break
		}
	}

	// Verifica se o comando foi encontrado
	if !found {
		t.Fatal("O comando 'publicar-links' não foi encontrado.")
	}

	// Verifica a Descrição
	if commandFound.Definition.Description != "Publica uma secção de links num canal, ou atualiza a que já lá está" {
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

	// Só se pode publicar em canais de texto e de anúncios
	if want := []discord.ChannelType{discord.ChannelTypeGuildText, discord.ChannelTypeGuildNews}; !slices.Equal(opt2.ChannelTypes, want) {
		t.Fatalf("Tipos de canal incorretos. Esperado: %v, Encontrado: %v", want, opt2.ChannelTypes)
	}

	checkSectionChoices(t, opt1)

	// Verifica o cooldown
	if commandFound.Cooldown != 5*time.Second {
		t.Fatalf("O cooldown devia ser 5s, mas é: %s", commandFound.Cooldown)
	}
}

// TestPublishLinksHandler verifica se a secção é publicada no canal escolhido, ou atualizada se já lá estiver
func TestPublishLinksHandler(t *testing.T) {
	const linksPath = "/channels/" + testLinksID + "/messages"
	const destPath = "/channels/" + testDestID + "/messages"
	const messageURL = "https://discord.com/channels/" + testGuildID + "/" + testDestID + "/"

	const byBot = `{"id": "2", "author": {"id": "` + testAppID + `"}, "embeds": [{"title": "Links Úteis", "description": "Links gerais úteis para o teu percurso académico na Universidade de Évora ao lado do NEEI-UÉ.\n\n[Antigo](https://y)"}]}`
	const byBotOlder = `{"id": "1", "author": {"id": "` + testAppID + `"}, "embeds": [{"title": "Links Úteis", "description": "Links gerais úteis para o teu percurso académico na Universidade de Évora ao lado do NEEI-UÉ.\n\n[Antigo](https://y)"}]}`
	const byPerson = `{"id": "3", "author": {"id": "` + testModID + `"}, "embeds": [{"title": "Links Úteis"}]}`
	const otherSection = `{"id": "4", "author": {"id": "` + testAppID + `"}, "embeds": [{"title": "Drives de Resumos"}]}`
	const announcement = `{"id": "6", "author": {"id": "` + testAppID + `"}, "embeds": [{"title": "Links Úteis", "description": "Anúncio do /echo"}]}`
	const plain = `{"id": "5", "author": {"id": "` + testAppID + `"}, "content": "Links Úteis"}`

	tests := []struct {
		name       string
		secao      string
		history    string // mensagens do canal de destino
		histStatus int
		sendStatus int
		want       []string // pedidos entre a leitura dos links e a resposta
		wantColor  int
		wantMsg    string
	}{
		{"canal vazio", "links-uteis", "[]", 200, 200, []string{"GET " + destPath, "POST " + destPath},
			commands.ColorSuccess, "Secção **Links Úteis** publicada em <#" + testDestID + ">. [Ver mensagem](" + messageURL + "77)"},
		{"sem uma cópia do bot", "links-uteis", "[" + plain + "," + announcement + "," + otherSection + "," + byPerson + "]", 200, 200, []string{"GET " + destPath, "POST " + destPath},
			commands.ColorSuccess, "publicada em"},
		{"já publicada", "links-uteis", "[" + byPerson + "," + announcement + "," + otherSection + "," + byBot + "," + byBotOlder + "]", 200, 200, []string{"GET " + destPath, "PATCH " + destPath + "/2"},
			commands.ColorSuccess, "Secção **Links Úteis** atualizada em <#" + testDestID + ">. [Ver mensagem](" + messageURL + "2)"},
		{"secção em falta", "genericos", "[]", 200, 200, nil,
			commands.ColorWarning, "Secção `genericos` não encontrada."},
		{"destino ilegível", "links-uteis", `{"code": 50001}`, 403, 200, []string{"GET " + destPath},
			commands.ColorError, "Não consegui ler o canal <#" + testDestID + ">"},
		{"sem permissão para publicar", "links-uteis", "[]", 200, 403, []string{"GET " + destPath, "POST " + destPath},
			commands.ColorError, "Não consegui publicar em <#" + testDestID + ">"},
		{"falha ao atualizar", "links-uteis", "[" + byBot + "]", 200, 403, []string{"GET " + destPath, "PATCH " + destPath + "/2"},
			commands.ColorError, "Não consegui publicar em <#" + testDestID + ">"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := discordtest.New(t)
			respondLinks(t, s, "SECCAO: links-uteis\nNome | https://x")
			s.Respond(http.MethodGet, destPath, tt.histStatus, tt.history)
			s.Respond(http.MethodPost, destPath, tt.sendStatus, `{"id": "77"}`)
			s.Respond(http.MethodPatch, destPath+"/2", tt.sendStatus, `{"id": "2"}`)

			runCommand(t, s, &config.Config{LinksChannelID: testLinksID}, "publicar-links",
				stringOption("secao", tt.secao), channelOption("canal", testDestID))

			checkRequests(t, s, slices.Concat([]string{"GET " + linksPath}, tt.want, []string{"PATCH " + replyPath})...)
			checkReply(t, s, tt.wantColor, tt.wantMsg)

			// Verifica o embed publicado
			if tt.wantColor != commands.ColorSuccess {
				return
			}
			method, path, _ := strings.Cut(tt.want[len(tt.want)-1], " ")
			m := sentMessage(t, s, method, path)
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

// TestPublishLinksUnconfigured verifica que nada é publicado sem o canal de links
func TestPublishLinksUnconfigured(t *testing.T) {
	s := discordtest.New(t)
	runCommand(t, s, &config.Config{}, "publicar-links", stringOption("secao", "links-uteis"), channelOption("canal", testDestID))
	checkRequests(t, s, "PATCH "+replyPath)
	checkReply(t, s, commands.ColorError, "Canal de links não configurado")
}

// TestEmbedDescriptionLimit verifica que uma secção com muitos links cabe sempre num embed
func TestEmbedDescriptionLimit(t *testing.T) {
	section, _ := commands.FindSection("drives-resumos")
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
