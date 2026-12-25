package queue

import (
	"NEEI-DiscordBot/internal/discordtest"
	"strings"
	"testing"

	"github.com/disgoorg/disgo/events"
)

// TestEnqueueFull verifica que o aviso edita a resposta, porque o comando já foi confirmado
func TestEnqueueFull(t *testing.T) {
	// Uma fila só deste teste, para não ficar cheia para os outros
	old := requestQueue
	requestQueue = make(chan Request, 1)
	t.Cleanup(func() { requestQueue = old })

	s := discordtest.New(t)
	e := s.SlashCommand(t, `{
		"id": "1", "application_id": "2", "type": 2, "token": "tok", "version": 1,
		"guild_id": "10", "channel": {"id": "20", "type": 0},
		"member": {"user": {"id": "40", "username": "ana"}, "roles": [], "permissions": "0"},
		"data": {"id": "5", "type": 1, "name": "teste"}
	}`)
	for range cap(requestQueue) + 1 {
		Enqueue(e, func(*events.ApplicationCommandInteractionCreate) {})
	}

	requests := s.Requests()
	if len(requests) != 1 || requests[0].Method != "PATCH" || !strings.Contains(requests[0].Body, "Bot sobrecarregado. Tenta novamente") {
		t.Fatalf("Esperava um aviso, Encontrado: %+v", requests)
	}
}
