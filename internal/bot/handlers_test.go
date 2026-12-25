package bot

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"NEEI-DiscordBot/internal/commands"
	"NEEI-DiscordBot/internal/discordtest"
	"NEEI-DiscordBot/internal/queue"

	"github.com/disgoorg/disgo/events"
)

func TestLinksNavigation(t *testing.T) {
	tests := []struct {
		customID, title string
		index           int
	}{
		{"links_next_0", "Drives de Resumos", 1},
		{"links_next_1", "Redes Sociais do NEEI", 2},
		{"links_prev_1", "Links Úteis", 0},
		// Fora dos limites fica na última ou na primeira secção
		{"links_next_2", "Redes Sociais do NEEI", 2},
		{"links_prev_0", "Links Úteis", 0},
	}

	for _, tt := range tests {
		t.Run(tt.customID, func(t *testing.T) {
			s := discordtest.New(t)
			s.Respond("GET", "/channels/22/messages", 200, `[
				{"id": "1", "channel_id": "22", "content": "SECCAO: redes-sociais\nInstagram | https://exemplo.pt/ig"},
				{"id": "2", "channel_id": "22", "content": "SECCAO: drives-resumos\nDrive | https://exemplo.pt/drive"},
				{"id": "3", "channel_id": "22", "content": "SECCAO: links-uteis\nSIIUE | https://exemplo.pt/siiue"}
			]`)
			buttonHandler(testConfig())(s.Component(t, button(tt.customID)))

			res := body[response](t, s, "POST", callbackPath)
			if res.Type != 7 || len(res.Data.Embeds) != 1 || res.Data.Embeds[0].Title != tt.title {
				t.Fatalf("Esperava atualizar a mensagem para %q, Encontrado: %+v", tt.title, res)
			}
			if len(res.Data.Components) != 1 || len(res.Data.Components[0].Components) != 2 {
				t.Fatalf("Esperava dois botões de navegação, Encontrado: %+v", res.Data.Components)
			}
			prev, next := res.Data.Components[0].Components[0], res.Data.Components[0].Components[1]
			if prev.CustomID != fmt.Sprintf("links_prev_%d", tt.index) || prev.Disabled != (tt.index == 0) {
				t.Fatalf("Botão anterior incorreto: %+v", prev)
			}
			if next.CustomID != fmt.Sprintf("links_next_%d", tt.index) || next.Disabled != (tt.index == 2) {
				t.Fatalf("Botão seguinte incorreto: %+v", next)
			}
		})
	}
}

// TestLinksNavigationEmpty verifica um botão antigo depois de o canal de links ficar sem secções
func TestLinksNavigationEmpty(t *testing.T) {
	for _, customID := range []string{"links_next_0", "links_prev_1"} {
		s := discordtest.New(t)
		s.Respond("GET", "/channels/22/messages", 200, `[]`)
		buttonHandler(testConfig())(s.Component(t, button(customID)))

		res := body[response](t, s, "POST", callbackPath)
		if res.Type != 4 || res.Data.Flags != 64 || !strings.Contains(res.Data.Content, "Nenhuma secção encontrada") {
			t.Fatalf("Esperava um aviso, Encontrado: %+v", res)
		}
	}
}

// useCommand regista só este comando durante o teste e devolve o canal que recebe cada execução
func useCommand(t *testing.T, cmd commands.BotCommand) <-chan struct{} {
	t.Helper()
	ran := make(chan struct{}, 10)
	cmd.Handler = func(*events.ApplicationCommandInteractionCreate) { ran <- struct{}{} }

	oldMap := commands.CommandMap
	commands.CommandMap = map[string]commands.BotCommand{"teste": cmd}
	resetCooldowns()
	ctx, cancel := context.WithCancel(context.Background())
	queue.StartQueue(ctx)
	t.Cleanup(func() {
		cancel()
		commands.CommandMap = oldMap
		resetCooldowns()
	})
	return ran
}

func resetCooldowns() {
	cooldownMutex.Lock()
	defer cooldownMutex.Unlock()
	clear(userCooldowns)
}

func waitRun(t *testing.T, ran <-chan struct{}) {
	t.Helper()
	select {
	case <-ran:
	case <-time.After(5 * time.Second):
		t.Fatal("O comando não foi executado.")
	}
}

func slash(name string) string {
	return interaction(2, fmt.Sprintf(`{"id": "5", "type": 1, "name": %q}`, name))
}

func TestSlashCommandAuthorized(t *testing.T) {
	for _, tt := range []struct {
		name  string
		cmd   commands.BotCommand
		flags int
	}{
		{"com um dos cargos, ephemeral", commands.BotCommand{RequiredRoles: []string{"999", "200"}, Ephemeral: true}, 64},
		{"sem cargos necessários, público", commands.BotCommand{}, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ran := useCommand(t, tt.cmd)
			s := discordtest.New(t)
			slashCommandHandler(s.SlashCommand(t, slash("teste")))
			expectDeferred(t, s, tt.flags)
			waitRun(t, ran)
		})
	}
}

func TestSlashCommandRefused(t *testing.T) {
	for _, tt := range []struct{ name, command, expected string }{
		{"sem o cargo", "teste", "Acesso restrito aos cargos autorizados."},
		{"comando desconhecido", "outro", "Comando desconhecido."},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ran := useCommand(t, commands.BotCommand{RequiredRoles: []string{"999"}})
			s := discordtest.New(t)
			slashCommandHandler(s.SlashCommand(t, slash(tt.command)))
			expectEphemeral(t, s, tt.expected)
			if len(ran) != 0 {
				t.Fatal("O comando não devia ter sido executado.")
			}
		})
	}
}

func TestSlashCommandDM(t *testing.T) {
	useCommand(t, commands.BotCommand{})
	s := discordtest.New(t)
	slashCommandHandler(s.SlashCommand(t, `{
		"id": "1", "application_id": "2", "type": 2, "token": "tok", "version": 1,
		"channel_id": "20", "channel": {"id": "20", "type": 1},
		"user": {"id": "40", "username": "ana", "discriminator": "0"},
		"data": {"id": "5", "type": 1, "name": "teste"}
	}`))
	if r := s.Requests(); len(r) != 0 {
		t.Fatalf("Um comando por DM devia ser ignorado, Encontrado: %+v", r)
	}
}

func TestSlashCommandCooldown(t *testing.T) {
	ran := useCommand(t, commands.BotCommand{Cooldown: time.Minute})

	first := discordtest.New(t)
	slashCommandHandler(first.SlashCommand(t, slash("teste")))
	expectDeferred(t, first, 0)
	waitRun(t, ran)

	second := discordtest.New(t)
	slashCommandHandler(second.SlashCommand(t, slash("teste")))
	res := body[response](t, second, "POST", callbackPath)
	if res.Type != 4 || res.Data.Flags != 64 || !strings.HasPrefix(res.Data.Content, "Comando em cooldown. Tente novamente em ") {
		t.Fatalf("A segunda utilização devia ser recusada, Encontrado: %+v", res)
	}

	// O cooldown é de cada utilizador
	other := discordtest.New(t)
	slashCommandHandler(other.SlashCommand(t, strings.Replace(slash("teste"), `"id": "40"`, `"id": "41"`, 1)))
	expectDeferred(t, other, 0)
	waitRun(t, ran)
}
