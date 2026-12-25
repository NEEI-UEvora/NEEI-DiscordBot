package tests

import (
	"NEEI-DiscordBot/internal/commands"
	"slices"
	"testing"

	"github.com/disgoorg/disgo/discord"
)

// TestSections verifica os textos das secções e os limites do Discord onde são usados
func TestSections(t *testing.T) {
	var keys []string
	for _, section := range commands.Sections {
		keys = append(keys, section.Key)
		if section.Title == "" || section.Description == "" {
			t.Errorf("Secção '%s' sem título ou descrição.", section.Key)
		}
		if title := "Editar " + section.Title; len([]rune(title)) > 45 {
			t.Errorf("O título do formulário não cabe em 45 caracteres: %q", title)
		}
	}
	if want := []string{"links-uteis", "drives-resumos", "genericos", "redes-sociais"}; !slices.Equal(keys, want) {
		t.Fatalf("Secções incorretas. Esperado: %q, Encontrado: %q", want, keys)
	}
	if _, ok := commands.FindSection("outra"); ok {
		t.Error("Uma chave desconhecida não devia ter secção.")
	}
}

func TestParseLinksHeader(t *testing.T) {
	tests := []struct {
		header string
		ok     bool
	}{
		{"SECCAO: genericos", true},
		{"SECCAO:genericos", true},
		{"  SECCAO:  genericos  ", true},
		{"SECÇÃO: genericos", true},
		{"secção: genericos", true},
		{"Secção: genericos", true},
		{"seccao: genericos", true},
		{"SECCAO genericos", false},
		{"SECCAO : genericos", false},
		{"SECAO: genericos", false},
		{"A SECCAO: genericos", false},
		{"SECCAO: Genericos", false},
		{"SECCAO: outra", false},
		{"SECCAO:", false},
	}
	for _, tt := range tests {
		sections := commands.ParseLinksFromMessages([]discord.Message{{Content: tt.header + "\nNome | https://x"}})
		if _, ok := sections["genericos"]; ok != tt.ok || len(sections) > 1 {
			t.Errorf("%q: esperado %v, encontrado %+v", tt.header, tt.ok, sections)
		}
	}
}

// TestParseLinksMessages verifica que conta a mensagem mais recente que tenha links
func TestParseLinksMessages(t *testing.T) {
	sections := commands.ParseLinksFromMessages([]discord.Message{
		{ID: 5, Content: ""},
		{ID: 4, Content: "SECCAO: genericos"},
		{ID: 3, Content: "SECCAO: genericos\nsem separador\n | https://x\nNome |"},
		{ID: 2, Author: discord.User{ID: 9}, Content: "SECÇÃO: genericos\nNovo | https://a|b\n\nlinha solta\n  Outro|https://c "},
		{ID: 1, Content: "SECCAO: genericos\nAntigo | https://x"},
	})

	section := sections["genericos"]
	want := []commands.LinkItem{{Name: "Novo", URL: "https://a|b"}, {Name: "Outro", URL: "https://c"}}
	if len(sections) != 1 || !slices.Equal(section.Links, want) {
		t.Fatalf("Links incorretos. Esperado: %+v, Encontrado: %+v", want, sections)
	}
	if section.MessageID != 2 || section.AuthorID != 9 || section.Title != "Recursos Genéricos de Informática" {
		t.Errorf("Secção incorreta: %+v", section)
	}

	// Os links lidos não podem ficar guardados na lista das secções
	if clean, _ := commands.FindSection("genericos"); len(clean.Links) != 0 {
		t.Errorf("A lista das secções foi alterada: %+v", clean)
	}
}
