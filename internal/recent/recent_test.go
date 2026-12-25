package recent

import (
	"reflect"
	"sync"
	"testing"
	"time"
)

var start = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

func TestTake(t *testing.T) {
	messages := New[string](10*time.Minute, 10)
	messages.Add("ana", "geral", "antiga", start)
	messages.Add("ana", "geral", "1", start.Add(5*time.Minute))
	messages.Add("rui", "geral", "2", start.Add(6*time.Minute))
	messages.Add("ana", "duvidas", "3", start.Add(7*time.Minute))
	messages.Add("ana", "geral", "4", start.Add(8*time.Minute))
	now := start.Add(11 * time.Minute)

	want := map[string][]string{"geral": {"1", "4"}, "duvidas": {"3"}}
	if got := messages.Take("ana", now); !reflect.DeepEqual(got, want) {
		t.Errorf("Take = %v, esperado %v", got, want)
	}
	if got := messages.Take("ana", now); len(got) != 0 {
		t.Errorf("o segundo Take devia vir vazio, devolveu %v", got)
	}
	if got := messages.Take("rui", now); len(got) != 1 {
		t.Errorf("as mensagens de outra pessoa não deviam mudar, devolveu %v", got)
	}
}

func TestAddLimit(t *testing.T) {
	messages := New[int](time.Minute, 2)
	for message := 1; message <= 4; message++ {
		messages.Add(0, 0, message, start)
	}
	want := map[int][]int{0: {3, 4}}
	if got := messages.Take(0, start); !reflect.DeepEqual(got, want) {
		t.Errorf("Take = %v, esperado %v", got, want)
	}
}

func TestClean(t *testing.T) {
	messages := New[int](time.Minute, 5)
	messages.Add(1, 0, 1, start)
	messages.Add(2, 0, 2, start)
	messages.Add(2, 0, 3, start.Add(time.Minute))
	messages.Clean(start.Add(90 * time.Second))

	if len(messages.entries) != 1 || len(messages.entries[2]) != 1 {
		t.Errorf("só devia ficar a mensagem 3, ficou %v", messages.entries)
	}
}

func TestConcurrentUse(t *testing.T) {
	messages := New[int](time.Minute, 5)
	var group sync.WaitGroup
	for user := range 20 {
		group.Go(func() {
			messages.Add(user%3, 0, user, start)
			messages.Clean(start)
			messages.Take(user%3, start)
		})
	}
	group.Wait()
}
