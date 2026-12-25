// Package moderation contém as regras de moderação que não dependem do Discord
package moderation

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

const day = 24 * time.Hour

// Erros de ParseDuration, para a resposta explicar o que está errado
var (
	ErrDurationFormat = errors.New("formato de tempo inválido")
	ErrDurationRange  = errors.New("tempo fora dos limites")
)

// ParseDuration lê um tempo como 20s, 15m, 1h30m, 7d ou 1d12h, entre minimum e maximum
func ParseDuration(value string, minimum, maximum time.Duration) (time.Duration, error) {
	value = strings.ToLower(strings.TrimSpace(value))

	var total time.Duration
	rest := value
	if daysStr, after, ok := strings.Cut(value, "d"); ok {
		// 16 bits chegam para qualquer limite do Discord e evitam overflow
		days, err := strconv.ParseUint(daysStr, 10, 16)
		if err != nil {
			return 0, fmt.Errorf("%w: %q", ErrDurationFormat, value)
		}
		total = time.Duration(days) * day
		rest = after
		if rest == "" {
			rest = "0s"
		}
	}

	// O sinal só faria sentido para tempos negativos, que nunca aceitamos
	if strings.ContainsAny(rest, "+-") {
		return 0, fmt.Errorf("%w: %q", ErrDurationFormat, value)
	}
	parsed, err := time.ParseDuration(rest)
	if err != nil {
		return 0, fmt.Errorf("%w: %q", ErrDurationFormat, value)
	}

	// Comparar por subtração evita overflow na soma
	if parsed > maximum-total || total+parsed < minimum {
		return 0, fmt.Errorf("%w: %q", ErrDurationRange, value)
	}
	return total + parsed, nil
}
