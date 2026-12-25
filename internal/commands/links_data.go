package commands

import (
	"fmt"
	"strings"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/snowflake/v2"
)

// LinkItem representa um link com nome e URL
type LinkItem struct {
	Name string
	URL  string
}

// LinkSection representa uma secção de links
type LinkSection struct {
	Key         string // chave usada no canal de links e nos comandos
	Title       string
	Description string
	Color       int
	Links       []LinkItem

	// Mensagem do canal de links de onde vieram os links
	MessageID snowflake.ID
	AuthorID  snowflake.ID
}

// maxEmbedDescription é o limite do Discord para a descrição de um embed
const maxEmbedDescription = 4096

// EmbedDescription junta a descrição e os links da secção. Se não couberem todos, diz quantos faltam.
// Os links vão na descrição porque um campo do embed só aceita 1024 caracteres.
func (section LinkSection) EmbedDescription() string {
	// Espaço guardado para a linha que diz quantos links faltam
	const reserved = 50

	text := section.Description + "\n\n"
	for i, link := range section.Links {
		line := "[" + link.Name + "](" + link.URL + ")\n"
		// Contamos bytes, que nunca são menos do que os caracteres que o Discord conta
		if len(text)+len(line) > maxEmbedDescription-reserved {
			return text + fmt.Sprintf("… e mais %d links.", len(section.Links)-i)
		}
		text += line
	}
	return text
}

// Sections são as secções que existem, pela ordem em que aparecem. É o único sítio a mudar para
// acrescentar uma. Os links não estão aqui, vêm da leitura do canal.
var Sections = []LinkSection{
	{
		Key:         "links-uteis",
		Title:       "Links Úteis",
		Description: "Links gerais úteis para o teu percurso académico na Universidade de Évora ao lado do NEEI-UÉ.",
		Color:       ColorDefault,
	},
	{
		Key:         "drives-resumos",
		Title:       "Drives de Resumos",
		Description: "Drives e recursos de estudo partilhados pela comunidade.",
		Color:       ColorDefault,
	},
	{
		Key:         "genericos",
		Title:       "Recursos Genéricos de Informática",
		Description: "Recursos genéricos que podem ser úteis para os estudantes de informática.",
		Color:       ColorDefault,
	},
	{
		Key:         "redes-sociais",
		Title:       "Redes Sociais do NEEI",
		Description: "Segue-nos nas nossas redes sociais para estares sempre a par das novidades.",
		Color:       ColorDefault,
	},
}

// FindSection devolve a secção com esta chave, ainda sem links
func FindSection(key string) (LinkSection, bool) {
	for _, section := range Sections {
		if section.Key == key {
			return section, true
		}
	}
	return LinkSection{}, false
}

// sectionOption é a opção dos comandos para escolher uma secção
func sectionOption(description string) discord.ApplicationCommandOptionString {
	var choices []discord.ApplicationCommandOptionChoiceString
	for _, section := range Sections {
		choices = append(choices, discord.ApplicationCommandOptionChoiceString{Name: section.Title, Value: section.Key})
	}
	return discord.ApplicationCommandOptionString{
		Name:        "secao",
		Description: description,
		Required:    true,
		Choices:     choices,
	}
}

// sectionHeader é a primeira linha da mensagem de uma secção no canal de links
func sectionHeader(key string) string { return "SECCAO: " + key }

// parseSectionHeader lê a chave da secção. Aceita "SECCAO:" e "SECÇÃO:", em maiúsculas ou minúsculas.
func parseSectionHeader(line string) (key string, ok bool) {
	word, key, ok := strings.Cut(strings.TrimSpace(line), ":")
	if !ok || (!strings.EqualFold(word, "SECCAO") && !strings.EqualFold(word, "SECÇÃO")) {
		return "", false
	}
	return strings.TrimSpace(key), true
}

// splitLinkLine separa o nome e o URL de uma linha "Nome | URL"
func splitLinkLine(line string) (link LinkItem, ok bool) {
	name, url, ok := strings.Cut(line, "|")
	return LinkItem{Name: strings.TrimSpace(name), URL: strings.TrimSpace(url)}, ok
}

// formatLinks escreve os links no formato do canal, um por linha
func formatLinks(links []LinkItem) string {
	lines := make([]string, len(links))
	for i, link := range links {
		lines[i] = link.Name + " | " + link.URL
	}
	return strings.Join(lines, "\n")
}

// ParseLinksFromMessages lê as mensagens do canal e devolve as secções com os links
// Formato esperado de cada mensagem no canal:
//
//	SECCAO: links-uteis
//	Nome do Link | https://url.com
//	Nome de outro Link | https://outro.com
//	e assim sucessivamente
func ParseLinksFromMessages(messages []discord.Message) map[string]LinkSection {
	result := map[string]LinkSection{}

	// Itera pelas mensagens e tenta extrair as secções e os links
	for _, msg := range messages {
		lines := strings.Split(strings.TrimSpace(msg.Content), "\n")

		key, ok := parseSectionHeader(lines[0])
		if !ok {
			continue
		}

		// Ignora se já existe uma versão mais recente desta secção
		if _, exists := result[key]; exists {
			continue
		}

		// Verifica se a secção é uma das que existem
		section, ok := FindSection(key)
		if !ok {
			continue
		}

		// Faz parse dos links
		for _, line := range lines[1:] {
			if link, ok := splitLinkLine(line); ok && link.Name != "" && link.URL != "" {
				section.Links = append(section.Links, link)
			}
		}

		// Se não houver links válidos, ignora esta secção
		if len(section.Links) == 0 {
			continue
		}

		section.MessageID = msg.ID
		section.AuthorID = msg.Author.ID
		result[key] = section
	}

	return result
}
