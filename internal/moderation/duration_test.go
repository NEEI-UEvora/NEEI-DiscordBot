package moderation

import (
	"errors"
	"testing"
	"time"
)

func TestParseDuration(t *testing.T) {
	const maximum = 28 * day

	tests := []struct {
		value string
		want  time.Duration
		err   error
	}{
		{"20s", 20 * time.Second, nil},
		{" 15m ", 15 * time.Minute, nil},
		{"1h30m", 90 * time.Minute, nil},
		{"7d", 7 * day, nil},
		{"7D", 7 * day, nil},
		{"1d12h", 36 * time.Hour, nil},
		{"28d", maximum, nil},
		{"0s", 0, ErrDurationRange},
		{"0d", 0, ErrDurationRange},
		{"500ms", 0, ErrDurationRange},
		{"28d1s", 0, ErrDurationRange},
		{"65535d", 0, ErrDurationRange},
		{"2000000h", 0, ErrDurationRange},
		{"-5m", 0, ErrDurationFormat},
		{"-1d", 0, ErrDurationFormat},
		{"1d-5m", 0, ErrDurationFormat},
		{"99999999d", 0, ErrDurationFormat},
		{"d", 0, ErrDurationFormat},
		{"1h1d", 0, ErrDurationFormat},
		{"90", 0, ErrDurationFormat},
		{"", 0, ErrDurationFormat},
		{"amanhã", 0, ErrDurationFormat},
	}

	for _, test := range tests {
		t.Run(test.value, func(t *testing.T) {
			got, err := ParseDuration(test.value, time.Second, maximum)
			if got != test.want || !errors.Is(err, test.err) {
				t.Errorf("ParseDuration(%q) = %v, %v; esperado %v, %v", test.value, got, err, test.want, test.err)
			}
		})
	}
}

func TestFormatDuration(t *testing.T) {
	tests := map[time.Duration]string{
		0:                "0 segundos",
		time.Second:      "1 segundo",
		10 * time.Minute: "10 minutos",
		90 * time.Minute: "1 hora e 30 minutos",
		28 * day:         "28 dias",
		day + 2*time.Hour + 3*time.Minute + 1500*time.Millisecond: "1 dia, 2 horas, 3 minutos e 1 segundo",
	}
	for d, want := range tests {
		if got := FormatDuration(d); got != want {
			t.Errorf("FormatDuration(%s) = %q, esperado %q", d, got, want)
		}
	}
}
