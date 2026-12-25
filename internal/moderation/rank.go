package moderation

// Rank é o lugar de alguém na hierarquia do servidor
type Rank struct {
	Owner    bool // Dono do servidor, acima de todos os cargos
	Position int  // Posição do cargo mais alto, 0 sem cargos
}

// NewRank calcula o lugar de um membro a partir dos cargos dele e das posições dos cargos do servidor
func NewRank[ID comparable](owner bool, roles []ID, positions map[ID]int) Rank {
	rank := Rank{Owner: owner}
	for _, role := range roles {
		rank.Position = max(rank.Position, positions[role])
	}
	return rank
}

// Above indica se r está acima de other. Dois membros com o mesmo cargo não estão acima um do outro.
func (r Rank) Above(other Rank) bool {
	if r.Owner || other.Owner {
		return r.Owner && !other.Owner
	}
	return r.Position > other.Position
}
