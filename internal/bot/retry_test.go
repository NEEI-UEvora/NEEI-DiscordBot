package bot

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRetryTransport(t *testing.T) {
	tests := []struct {
		name       string
		failures   int
		failWith   int
		wantStatus int
		wantCalls  int
	}{
		{"sem falhas", 0, http.StatusBadGateway, http.StatusOK, 1},
		{"502 momentâneo", 2, http.StatusBadGateway, http.StatusOK, 3},
		{"502 permanente", 100, http.StatusBadGateway, http.StatusBadGateway, 4},
		{"outros erros não são repetidos", 100, http.StatusForbidden, http.StatusForbidden, 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				// O corpo tem de chegar completo em todas as tentativas
				if body, _ := io.ReadAll(r.Body); string(body) != "corpo" {
					t.Errorf("Corpo incorreto na tentativa %d: %q", calls, body)
				}
				if calls <= tt.failures {
					w.WriteHeader(tt.failWith)
				}
			}))
			defer server.Close()

			client := &http.Client{Transport: retryTransport{http.DefaultTransport}}
			res, err := client.Post(server.URL, "text/plain", strings.NewReader("corpo"))
			if err != nil {
				t.Fatal(err)
			}
			_ = res.Body.Close()

			if res.StatusCode != tt.wantStatus || calls != tt.wantCalls {
				t.Errorf("Esperado: %d em %d tentativas, Encontrado: %d em %d", tt.wantStatus, tt.wantCalls, res.StatusCode, calls)
			}
		})
	}
}
