package bot

import (
	"testing"
	"time"

	"NEEI-DiscordBot/internal/discordtest"
)

func TestMessageInMuteChannel(t *testing.T) {
	s := discordtest.New(t)
	before := time.Now()
	messageCreateHandler(testConfig())(s.GuildMessage(t, `{
		"id": "60", "channel_id": "21", "guild_id": "10", "content": "olá",
		"author": {"id": "40", "username": "ana"}, "member": {"roles": ["200"]}
	}`))

	member := body[struct {
		Until time.Time `json:"communication_disabled_until"`
	}](t, s, "PATCH", "/guilds/10/members/40")
	if d := member.Until.Sub(before); d < 10*time.Minute-time.Second || d > 11*time.Minute {
		t.Fatalf("O timeout devia ser de 10 minutos, mas é de %s", d)
	}
	if _, ok := s.Find("DELETE", "/channels/21/messages/60"); !ok || len(s.Requests()) != 2 {
		t.Fatalf("Esperava o timeout e apagar a mensagem, Encontrado: %+v", s.Requests())
	}
}

func TestMessageIgnored(t *testing.T) {
	tests := []struct{ name, payload string }{
		{"bot", `{"id": "60", "channel_id": "21", "guild_id": "10", "author": {"id": "2", "username": "bot", "bot": true}, "member": {"roles": []}}`},
		{"membro do NEEI", `{"id": "60", "channel_id": "21", "guild_id": "10", "author": {"id": "40", "username": "ana"}, "member": {"roles": ["200", "105"]}}`},
		{"webhook sem membro", `{"id": "60", "channel_id": "21", "guild_id": "10", "webhook_id": "70", "author": {"id": "70", "username": "webhook"}}`},
		{"outro canal", `{"id": "60", "channel_id": "20", "guild_id": "10", "author": {"id": "40", "username": "ana"}, "member": {"roles": []}}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := discordtest.New(t)
			messageCreateHandler(testConfig())(s.GuildMessage(t, tt.payload))
			if r := s.Requests(); len(r) != 0 {
				t.Fatalf("A mensagem devia ser ignorada, mas o bot fez: %+v", r)
			}
		})
	}
}
