// Package pending guarda em memória pedidos à espera de confirmação
package pending

import (
	"sync"
	"time"
)

// Requests lembra cada pedido até ser usado ou expirar. Perde-se quando o bot reinicia.
type Requests[ID comparable, T any] struct {
	window time.Duration

	mutex   sync.Mutex
	entries map[ID]T
}

// New cria um registo onde cada pedido expira ao fim da janela de tempo indicada
func New[ID comparable, T any](window time.Duration) *Requests[ID, T] {
	return &Requests[ID, T]{window: window, entries: make(map[ID]T)}
}

// Add guarda um pedido. O ID não pode ser reutilizado.
func (r *Requests[ID, T]) Add(id ID, request T) {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	r.entries[id] = request
	time.AfterFunc(r.window, func() { r.Take(id) })
}

// Get devolve um pedido sem o gastar
func (r *Requests[ID, T]) Get(id ID) (T, bool) {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	request, ok := r.entries[id]
	return request, ok
}

// Take devolve um pedido e esquece-o, por isso só um dos cliques de um duplo clique o recebe
func (r *Requests[ID, T]) Take(id ID) (T, bool) {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	request, ok := r.entries[id]
	delete(r.entries, id)
	return request, ok
}
