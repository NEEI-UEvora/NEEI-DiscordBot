package moderation

import "testing"

func TestRankAbove(t *testing.T) {
	positions := map[string]int{"membro": 1, "apoio": 3, "direcao": 5}

	member := NewRank(false, []string{"membro"}, positions)
	support := NewRank(false, []string{"apoio", "membro"}, positions)
	board := NewRank(false, []string{"membro", "direcao"}, positions)
	owner := NewRank(true, nil, positions)
	noRoles := NewRank(false, nil, positions)
	unknown := NewRank(false, []string{"apagado"}, positions)

	tests := []struct {
		name          string
		actor, target Rank
		want          bool
	}{
		{"cargo mais alto", support, member, true},
		{"cargo mais baixo", support, board, false},
		{"mesmo cargo", board, board, false},
		{"dono sem cargos", owner, board, true},
		{"contra o dono", board, owner, false},
		{"dono contra si próprio", owner, owner, false},
		{"alvo sem cargos", member, noRoles, true},
		{"cargo desconhecido não conta", unknown, member, false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := test.actor.Above(test.target); got != test.want {
				t.Errorf("Above = %v, esperado %v", got, test.want)
			}
		})
	}
}
