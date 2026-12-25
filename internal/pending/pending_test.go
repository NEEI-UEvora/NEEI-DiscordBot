package pending

import (
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func TestExpires(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		requests := New[int, string](5 * time.Minute)
		requests.Add(1, "ban")

		time.Sleep(5*time.Minute - time.Second)
		if got, ok := requests.Get(1); !ok || got != "ban" {
			t.Errorf("o pedido ainda devia existir, devolveu %q, %t", got, ok)
		}

		time.Sleep(2 * time.Second)
		synctest.Wait()
		if _, ok := requests.Take(1); ok {
			t.Error("o pedido devia ter expirado")
		}
		if len(requests.entries) != 0 {
			t.Errorf("os pedidos expirados não deviam ficar em memória: %v", requests.entries)
		}
	})
}

func TestTakeOnce(t *testing.T) {
	requests := New[int, string](time.Minute)
	requests.Add(1, "ban")

	var taken atomic.Int32
	var group sync.WaitGroup
	for range 20 {
		group.Go(func() {
			if _, ok := requests.Take(1); ok {
				taken.Add(1)
			}
		})
	}
	group.Wait()
	if n := taken.Load(); n != 1 {
		t.Errorf("o pedido devia ser usado uma vez, foi usado %d", n)
	}
}
