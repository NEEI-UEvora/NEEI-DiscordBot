// Package recent guarda em memória as mensagens recentes de cada pessoa
package recent

import (
	"sync"
	"time"
)

type entry[ID comparable] struct {
	channel, message ID
	at               time.Time
}

// Messages lembra os IDs das mensagens enviadas dentro de uma janela de tempo.
// Não guarda o texto. Perde-se quando o bot reinicia.
type Messages[ID comparable] struct {
	window time.Duration
	limit  int

	mutex   sync.Mutex
	entries map[ID][]entry[ID]
}

// New cria um registo com a janela de tempo e o máximo de mensagens por pessoa indicados
func New[ID comparable](window time.Duration, limit int) *Messages[ID] {
	return &Messages[ID]{window: window, limit: limit, entries: make(map[ID][]entry[ID])}
}

// Add regista uma mensagem, esquecendo a mais antiga da pessoa se passar do limite
func (m *Messages[ID]) Add(user, channel, message ID, at time.Time) {
	m.mutex.Lock()
	defer m.mutex.Unlock()

	list := append(m.entries[user], entry[ID]{channel, message, at})
	if extra := len(list) - m.limit; extra > 0 {
		list = append([]entry[ID](nil), list[extra:]...)
	}
	m.entries[user] = list
}

// Take devolve, por canal, as mensagens recentes da pessoa e esquece-as
func (m *Messages[ID]) Take(user ID, now time.Time) map[ID][]ID {
	m.mutex.Lock()
	defer m.mutex.Unlock()

	channels := make(map[ID][]ID)
	for _, e := range m.entries[user] {
		if now.Sub(e.at) <= m.window {
			channels[e.channel] = append(channels[e.channel], e.message)
		}
	}
	delete(m.entries, user)
	return channels
}

// Clean esquece as mensagens fora da janela de tempo. Deve correr de vez em quando,
// senão quem deixa de escrever fica em memória para sempre.
func (m *Messages[ID]) Clean(now time.Time) {
	m.mutex.Lock()
	defer m.mutex.Unlock()

	for user, list := range m.entries {
		var kept []entry[ID]
		for _, e := range list {
			if now.Sub(e.at) <= m.window {
				kept = append(kept, e)
			}
		}
		if len(kept) == 0 {
			delete(m.entries, user)
		} else {
			m.entries[user] = kept
		}
	}
}
