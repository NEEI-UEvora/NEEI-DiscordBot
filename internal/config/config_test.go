package config

import (
	"bytes"
	"testing"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

func TestAutoMuteDuration(t *testing.T) {
	t.Setenv("TOKEN", "teste")

	for _, tt := range []struct {
		value string
		want  int
	}{
		{"15", 15},
		{"40320", 40320},
		{"", 60},
		{"0", 60},
		{"-5", 60},
		{"40321", 60},
		{"60m", 60},
		{"15.5", 60},
	} {
		t.Run(tt.value, func(t *testing.T) {
			t.Setenv("AUTO_MUTE_DURATION", tt.value)
			cfg, err := LoadConfig()
			if err != nil {
				t.Fatal(err)
			}
			if cfg.AutoMuteDuration != tt.want {
				t.Errorf("Duração incorreta. Esperado: %d, Encontrado: %d", tt.want, cfg.AutoMuteDuration)
			}
		})
	}
}

// No Docker as variáveis vêm do ambiente e não há local.env, o que não é um problema
func TestEnvironmentWithoutFile(t *testing.T) {
	t.Setenv("TOKEN", "teste")

	var logs bytes.Buffer
	old := log.Logger
	log.Logger = zerolog.New(&logs)
	t.Cleanup(func() { log.Logger = old })

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Token != "teste" || logs.Len() > 0 {
		t.Errorf("Esperava o token do ambiente e nenhum aviso. Logs: %s", logs.String())
	}
}
