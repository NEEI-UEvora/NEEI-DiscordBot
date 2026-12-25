package tests

import (
	"NEEI-DiscordBot/internal/commands"
	"NEEI-DiscordBot/internal/config"
	"NEEI-DiscordBot/internal/discordtest"
	"context"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/disgoorg/disgo/gateway"
)

func TestEstadoCommand(t *testing.T) {
	// Criamos uma config dummy
	mockConfig := &config.Config{
		RoleDev:     "roledev",
		RoleDirecao: "roledirecao",
		RoleNEEI:    "roleneei",
	}

	// Buscamos o comando
	var commandFound commands.BotCommand
	found := false

	// Iteramos sobre os comandos
	for _, cmdConfig := range commands.ComandosLista {
		cmd := cmdConfig(mockConfig)
		if cmd.Definition.Name == "estado" {
			commandFound = cmd
			found = true
			break
		}
	}

	// Verifica se o comando foi encontrado
	if !found {
		t.Fatal("O comando 'estado' não foi encontrado.")
	}

	// Verifica a Descrição
	expectedDesc := "Mostra se o bot está bem ligado e configurado"
	if commandFound.Definition.Description != expectedDesc {
		t.Fatalf("Descrição incorreta do comando 'estado'. Esperado: %s, Encontrado: %s ", expectedDesc, commandFound.Definition.Description)
	}

	// Verifica se o Handler existe
	if commandFound.Handler == nil {
		t.Fatal("O Handler do comando é nulo.")
	}

	// A configuração só interessa a quem usou o comando
	if !commandFound.Ephemeral {
		t.Fatal("A resposta devia ser ephemeral.")
	}

	// Verifica as roles requeridas
	expectedRole := []string{"roledev", "roledirecao"}
	if len(commandFound.RequiredRoles) != len(expectedRole) {
		t.Fatalf("Número de roles incorretos. Esperado: %d, Encontrado: %d", len(expectedRole), len(commandFound.RequiredRoles))
	}
	for i, role := range commandFound.RequiredRoles {
		if role != expectedRole[i] {
			t.Fatalf("Role incorreta. Esperado: %s, Encontrado: %s", expectedRole[i], role)
		}
	}

	// Verifica o cooldown
	if commandFound.Cooldown != 0*time.Second {
		t.Fatalf("O cooldown devia ser 0, mas é: %s ", commandFound.Cooldown)
	}

}

// fakeGateway é uma ligação ao Discord com uma latência fixa
type fakeGateway struct {
	gateway.Gateway
	latency time.Duration
}

func (g fakeGateway) Latency() time.Duration { return g.latency }
func (g fakeGateway) Close(context.Context)  {}

func TestEstadoLatency(t *testing.T) {
	for _, tt := range []struct {
		name    string
		gateway gateway.Gateway
		want    string
	}{
		{"sem gateway", nil, "Sem ligação ao Discord"},
		{"antes da primeira medição", fakeGateway{latency: 0}, "Ainda sem medição"},
		{"à espera da resposta", fakeGateway{latency: -time.Minute}, "Ainda sem medição"},
		{"medida", fakeGateway{latency: 42 * time.Millisecond}, "42 ms"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := discordtest.New(t)
			s.Client.Gateway = tt.gateway
			runCommand(t, s, &config.Config{}, "estado")
			checkRequests(t, s, "PATCH "+replyPath)

			fields := reply(t, s).Embeds[0].Fields
			if len(fields) != 2 || fields[0].Value != tt.want {
				t.Fatalf("Latência incorreta. Esperado: %q, Encontrado: %+v", tt.want, fields)
			}
			if !regexp.MustCompile(`^<t:\d{10}:R>$`).MatchString(fields[1].Value) {
				t.Errorf("Tempo ligado incorreto: %q", fields[1].Value)
			}
		})
	}
}

func TestEstadoSettings(t *testing.T) {
	variables := []string{
		"LINKS_CHANNEL_ID", "FORBIDDEN_CHANNEL_ID", "LOG_CHANNEL_ID", "TICKET_LOG_CHANNEL_ID",
		"ROLE_DEV", "ROLE_DIRECAO", "ROLE_NEEI", "ROLE_DEPAPE", "ROLE_PRESI_DEPTEC", "ROLE_VICE_PRESI_DEPTEC",
		"ROLE_PRESI_APE", "ROLE_VICE_PRESI_APE",
	}
	full := config.Config{
		Token: "segredo", LinksChannelID: "9001", MuteChannelID: "9002", LogChannelID: "9003", TicketLogChannelID: "9004",
		RoleDev: "9005", RoleDirecao: "9006", RoleNEEI: "9007", RoleApoio: "9008", RolePresiDeptec: "9009",
		RoleVicePresiDeptec: "9010", RolePresiApe: "9011", RoleVicePresiApe: "9012",
	}
	oneMissing := full
	oneMissing.LogChannelID = ""

	for _, tt := range []struct {
		name    string
		cfg     config.Config
		missing []string
	}{
		{"tudo configurado", full, nil},
		{"falta uma", oneMissing, []string{"LOG_CHANNEL_ID"}},
		{"nada configurado", config.Config{Token: "segredo"}, variables},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := discordtest.New(t)
			runCommand(t, s, &tt.cfg, "estado")

			text := reply(t, s).text()
			for _, variable := range variables {
				if strings.Contains(text, "`"+variable+"`") != slices.Contains(tt.missing, variable) {
					t.Errorf("%s incorreta em: %s", variable, text)
				}
			}
			r, _ := s.Find("PATCH", replyPath)
			if strings.Contains(r.Body, "segredo") || strings.Contains(text, "90") {
				t.Errorf("O token e os IDs não podem ser mostrados: %s", r.Body)
			}
		})
	}
}
