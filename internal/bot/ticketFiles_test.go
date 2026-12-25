package bot

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"NEEI-DiscordBot/internal/discordtest"

	"github.com/disgoorg/disgo/discord"
)

type testFile struct {
	name, url string
	size      int
}

const cdn = "https://cdn.discordapp.com/"

// ticketMessage é o JSON de uma mensagem da Ana com estes ficheiros
func ticketMessage(id, content string, files ...testFile) string {
	attachments := make([]map[string]any, len(files))
	for i, f := range files {
		attachments[i] = map[string]any{"id": "7", "filename": f.name, "url": f.url, "size": f.size}
	}
	list, _ := json.Marshal(attachments)
	return fmt.Sprintf(`{"id": %q, "type": 0, "timestamp": "2026-12-25T10:00:00Z", "author": {"id": "40", "username": "ana"}, "content": %q, "attachments": %s}`, id, content, list)
}

// newFilesServer simula um ticket com estes ficheiros e em que cada mensagem publicada tem um ID
func newFilesServer(t *testing.T, files ...testFile) *discordtest.Server {
	t.Helper()
	s := newTicketServer(t, "ticket-ana", `null`)
	s.Respond("GET", ticketMessagesPath, 200, "["+ticketMessage("61", "olá", files...)+"]")
	s.Respond("POST", ticketLogPath, 200, `{"id": "90", "channel_id": "23"}`)
	return s
}

// uploads devolve o corpo de cada mensagem enviada para o canal da equipa
func uploads(s *discordtest.Server) (bodies []string) {
	for _, r := range s.Requests() {
		if r.Method == "POST" && r.Path == ticketLogPath {
			bodies = append(bodies, r.Body)
		}
	}
	return bodies
}

func TestTicketFilesCopied(t *testing.T) {
	var asked []string
	s := newFilesServer(t,
		testFile{"image.png", cdn + "a?ex=1", 3},
		testFile{"image.png", "https://media.discordapp.net/b", 5},
		testFile{`mau".txt`, cdn + "c", 5})
	useCDN(t, func(r *http.Request) (int, string) {
		asked = append(asked, r.URL.String())
		return 200, map[string]string{"/a": "um!", "/b": "dois!", "/c": "três"}[r.URL.Path]
	})
	confirmClose(t, s, ticketLogConfig())

	if want := []string{cdn + "a?ex=1", "https://media.discordapp.net/b", cdn + "c"}; !slices.Equal(asked, want) {
		t.Fatalf("Ficheiros pedidos incorretos: %q", asked)
	}
	sent := uploads(s)
	if len(sent) != 2 {
		t.Fatalf("Esperava a conversa e uma mensagem com os ficheiros, Encontrado: %d", len(sent))
	}
	// O número distingue ficheiros com o mesmo nome
	for _, part := range []string{`filename="1-image.png"`, "um!", `filename="2-image.png"`, "dois!", `filename="3-mau_.txt"`, "três"} {
		if !strings.Contains(sent[1], part) {
			t.Errorf("Falta %q no envio: %s", part, sent[1])
		}
	}
	if count(s, "DELETE", ticketPath) != 1 {
		t.Error("O ticket devia ter sido apagado.")
	}
}

// TestTicketFilesBatches verifica os limites de ficheiros e de tamanho de cada mensagem
func TestTicketFilesBatches(t *testing.T) {
	const big = 13 << 20
	small := slices.Repeat([]testFile{{"a", cdn + "small", 3}}, 23)
	for _, tt := range []struct {
		name  string
		files []testFile
		want  []int // ficheiros em cada mensagem
	}{
		{"muitos", small, []int{10, 10, 3}},
		{"grandes", []testFile{{"a", cdn + "big", big}, {"b", cdn + "big", big}}, []int{1, 1}},
		{"no limite", []testFile{{"a", cdn + "max", maxFileSize}}, []int{1}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := newFilesServer(t, tt.files...)
			useCDN(t, func(r *http.Request) (int, string) {
				return 200, strings.Repeat("x", map[string]int{"/small": 3, "/big": big, "/max": maxFileSize}[r.URL.Path])
			})
			confirmClose(t, s, ticketLogConfig())

			var got []int
			for _, sent := range uploads(s)[1:] {
				got = append(got, strings.Count(sent, `name="files[`))
				if len(sent) > 25<<20 {
					t.Errorf("O pedido tem %d bytes", len(sent))
				}
			}
			if !slices.Equal(got, tt.want) || count(s, "DELETE", ticketPath) != 1 {
				t.Errorf("Mensagens incorretas. Esperado: %v, Encontrado: %v", tt.want, got)
			}
		})
	}
}

func TestTicketFilesFail(t *testing.T) {
	good := testFile{"bom.txt", cdn + "good", 3}
	for _, tt := range []struct {
		name, reason string
		file         testFile
	}{
		{"grande demais", "tem mais de 20 MiB", testFile{"mau.txt", cdn + "bad", maxFileSize + 1}},
		{"apagado", "não foi possível descarregar", testFile{"mau.txt", cdn + "missing", 3}},
		{"redirecionado", "não foi possível descarregar", testFile{"mau.txt", cdn + "redirect", 3}},
		{"maior do que o anunciado", "não foi possível descarregar", testFile{"mau.txt", cdn + "good", 2}},
		{"outro endereço", "não foi possível descarregar", testFile{"mau.txt", "https://exemplo.pt/good", 3}},
		{"endereço parecido", "não foi possível descarregar", testFile{"mau.txt", "https://cdn.discordapp.com.exemplo.pt/good", 3}},
		{"sem https", "não foi possível descarregar", testFile{"mau.txt", "http://cdn.discordapp.com/good", 3}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := newFilesServer(t, good, tt.file)
			useCDN(t, func(r *http.Request) (int, string) {
				if r.URL.Host != "cdn.discordapp.com" || r.URL.Scheme != "https" {
					t.Errorf("O bot não devia pedir %s", r.URL)
				}
				return map[string]int{"/good": 200, "/redirect": 302}[r.URL.Path], "bom"
			})

			confirmClose(t, s, ticketLogConfig())
			expectNotDeleted(t, s, "`2-mau.txt`: "+tt.reason)
			res := body[message](t, s, "PATCH", originalPath)
			if strings.Contains(res.text(), "bom.txt") {
				t.Errorf("O ficheiro copiado não falhou: %q", res.text())
			}
			buttons := res.Components[0].Components
			if len(buttons) != 2 || buttons[0].Label != "Fechar sem os ficheiros" || buttons[0].Style != 4 || buttons[1].CustomID != "cancel" {
				t.Fatalf("Botões incorretos: %+v", buttons)
			}
			// O que já tinha sido publicado é retirado
			if copies, undone := len(uploads(s)), count(s, "DELETE", ticketLogPath+"/90"); copies != 2 || undone != 2 {
				t.Errorf("Publicadas %d mensagens e retiradas %d", copies, undone)
			}

			buttonHandler(ticketLogConfig())(s.Component(t, button(buttons[0].CustomID)))
			if count(s, "DELETE", ticketPath) != 1 {
				t.Fatal("O ticket devia ter sido apagado.")
			}
			note := uploads(s)[4]
			if !strings.Contains(note, "Ficheiros que não foram copiados") || !strings.Contains(note, "2-mau.txt") {
				t.Errorf("O registo devia dizer o que falta: %s", note)
			}
			if count(s, "DELETE", ticketLogPath+"/90") != 2 {
				t.Error("A cópia de um ticket fechado não pode ser apagada.")
			}
		})
	}
}

// TestTicketFilesUploadRefused verifica um envio recusado depois de a conversa já ter sido publicada
func TestTicketFilesUploadRefused(t *testing.T) {
	s := newFilesServer(t, testFile{"a.txt", cdn + "a", 3})
	useCDN(t, func(*http.Request) (int, string) { return 200, "bom" })
	s.After("POST", ticketLogPath, func() {
		s.Respond("POST", ticketLogPath, 413, `{"code": 40005, "message": "Request entity too large"}`)
	})
	confirmClose(t, s, ticketLogConfig())
	expectNotDeleted(t, s, "`1-a.txt`: o Discord recusou a cópia")
}

// TestFileListFits verifica que uma lista enorme cabe num embed
func TestFileListFits(t *testing.T) {
	useCDN(t, func(*http.Request) (int, string) { return 404, "" })
	var files []discord.Attachment
	for range 500 {
		files = append(files, discord.Attachment{Filename: strings.Repeat("ã", 260), URL: cdn + "x", Size: 1})
	}
	list := fileList((&ticketCopy{}).copyFiles(files))
	if len([]rune(list)) > 3900 || !strings.HasSuffix(list, "- E mais 470.") {
		t.Fatalf("Lista incorreta, com %d caracteres", len([]rune(list)))
	}
}

// TestTicketSupplement verifica que as mensagens enviadas durante a cópia também são copiadas
func TestTicketSupplement(t *testing.T) {
	s := newFilesServer(t, testFile{"a.txt", cdn + "a", 3})
	useCDN(t, func(*http.Request) (int, string) { return 200, "bom" })
	// A segunda leitura tem uma mensagem nova e a terceira não
	s.After("POST", ticketLogPath, func() {
		s.Respond("GET", ticketMessagesPath, 200, "["+ticketMessage("62", "esperem!", testFile{"b.txt", cdn + "b", 3})+"]")
	})
	confirmClose(t, s, ticketLogConfig())

	sent := uploads(s)
	if len(sent) != 4 {
		t.Fatalf("Esperava 4 mensagens, Encontrado: %q", sent)
	}
	if !strings.Contains(sent[2], "enquanto o ticket") || !strings.Contains(sent[2], "esperem!") || strings.Contains(sent[2], "olá") {
		t.Errorf("Suplemento incorreto: %s", sent[2])
	}
	if !strings.Contains(sent[3], `filename="2-b.txt"`) {
		t.Errorf("O ficheiro do suplemento devia continuar a numeração: %s", sent[3])
	}
	requests := s.Requests()
	if last, before := requests[len(requests)-1], requests[len(requests)-2]; last.Method != "DELETE" || before.Method != "GET" || before.Path != ticketMessagesPath {
		t.Error("A última coisa antes de apagar devia ser procurar mensagens novas.")
	}
}

// TestTicketNeverQuiet verifica que o ticket não é apagado se não pararem de escrever
func TestTicketNeverQuiet(t *testing.T) {
	s := newFilesServer(t)
	id := 61
	s.After("GET", ticketMessagesPath, func() {
		id++
		s.Respond("GET", ticketMessagesPath, 200, "["+ticketMessage(fmt.Sprint(id), "mais uma")+"]")
	})
	confirmClose(t, s, ticketLogConfig())
	expectNotDeleted(t, s, "Ainda há pessoas a escrever")
	if copies, undone := len(uploads(s)), count(s, "DELETE", ticketLogPath+"/90"); copies != 6 || undone != copies {
		t.Errorf("Publicadas %d mensagens e retiradas %d", copies, undone)
	}
}
