package commands

import (
	"NEEI-DiscordBot/internal/config"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf16"

	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"
	"github.com/rs/zerolog/log"
)

const (
	editLinksModalID = "editar-links" // o argumento é a chave da secção e o resumo dos links, separados por ":"
	editLinksInputID = "links"

	// maxMessageContent é o limite do Discord para o texto de uma mensagem
	maxMessageContent = 2000

	// maxLinkErrors é o número de linhas com erros que mostramos de uma vez, para a resposta caber num embed
	maxLinkErrors = 10

	// editLinksReadTimeout deixa tempo para avisar a pessoa antes dos 3 segundos que o Discord dá para responder
	editLinksReadTimeout = 2 * time.Second
)

func init() {
	AddCommand(func(cfg *config.Config) BotCommand {
		return BotCommand{
			Definition: discord.SlashCommandCreate{
				Name:        "editar-links",
				Description: "Abre um formulário para editar os links de uma secção",
				Options:     []discord.ApplicationCommandOption{sectionOption("Secção de links a editar")},
			},
			Handler:       makeEditLinksHandler(cfg),
			RequiredRoles: linksManagerRoles(cfg),
			Cooldown:      5 * time.Second,
			Ephemeral:     true,
			OpensModal:    true,
		}
	})
	AddModal(editLinksModalID, submitLinks)
}

// linksMutex impede que dois formulários enviados ao mesmo tempo passem os dois na verificação das mudanças
var linksMutex sync.Mutex

// linksHash resume os links de uma secção, para saber se mudaram enquanto o formulário esteve aberto
func linksHash(links string) string {
	sum := sha256.Sum256([]byte(links))
	return hex.EncodeToString(sum[:8])
}

// textLength conta os caracteres como as apps do Discord, em que um emoji pode valer dois
func textLength(text string) int { return len(utf16.Encode([]rune(text))) }

// maxLinksText é o que sobra para os links na mensagem de uma secção, depois da primeira linha
func maxLinksText(key string) int { return maxMessageContent - textLength(sectionHeader(key)+"\n") }

// makeEditLinksHandler retorna o handler que abre o formulário com os links atuais da secção
func makeEditLinksHandler(cfg *config.Config) func(*events.ApplicationCommandInteractionCreate) {
	return func(e *events.ApplicationCommandInteractionCreate) {
		key := e.SlashCommandInteractionData().String("secao")
		section, ok := FindSection(key)
		if !ok {
			SendEphemeral(e, "Essa secção não existe.")
			return
		}

		ctx, cancel := context.WithTimeout(context.Background(), editLinksReadTimeout)
		defer cancel()
		sections, problem := readSections(e.Client(), cfg, rest.WithCtx(ctx))
		if ctx.Err() != nil {
			problem = "O Discord demorou demasiado a responder. Tenta novamente."
		}
		if problem != "" {
			SendEphemeral(e, problem)
			return
		}

		// Se a secção ainda não existir no canal, o formulário abre vazio
		current := formatLinks(sections[key].Links)
		limit := maxLinksText(key)
		if length := textLength(current); length > limit {
			SendEphemeral(e, fmt.Sprintf(
				"Os links desta secção têm %d caracteres e o formulário só aceita %d. Edita a mensagem diretamente no canal, ou retira de lá alguns links e tenta de novo: %s",
				length, limit, linksMessageURL(e, snowflake.MustParse(cfg.LinksChannelID), sections[key].MessageID)))
			return
		}

		label := discord.NewLabel("Links", discord.TextInputComponent{
			CustomID:    editLinksInputID,
			Style:       discord.TextInputStyleParagraph,
			Placeholder: "Nome do link | https://exemplo.pt",
			Value:       current,
			Required:    true,
			MaxLength:   limit,
		})
		label.Description = "Um por linha, no formato: Nome | https://exemplo.pt"

		err := e.Modal(discord.ModalCreate{
			CustomID:   editLinksModalID + ":" + key + ":" + linksHash(current),
			Title:      "Editar " + section.Title,
			Components: []discord.LayoutComponent{label},
		})
		if err != nil {
			log.Error().Err(err).Str("command", "editar-links").Msg("Erro ao abrir o formulário dos links.")
		}
	}
}

// submitLinks valida o formulário e guarda os links no canal de links
func submitLinks(e *events.ModalSubmitInteractionCreate, cfg *config.Config, arg string) {
	// A pessoa pode ter perdido o cargo com o formulário aberto
	if !HasRole(e.Member(), linksManagerRoles(cfg)) {
		SendEphemeral(e, "Acesso restrito aos cargos autorizados.")
		return
	}
	if err := DeferResponse(e, true); err != nil {
		return
	}

	key, hash, _ := strings.Cut(arg, ":")
	logger := log.With().Str("command", "editar-links").Str("user", e.User().Username).Str("seccao", key).Logger()
	text := e.Data.Text(editLinksInputID)

	section, ok := FindSection(key)
	if !ok {
		ReplyError(e, "Essa secção já não existe."+SubmittedText(text))
		return
	}

	links, problems := parseLinksForm(text)
	if len(problems) > 0 {
		ReplyWarning(e, "Nada foi guardado, porque há linhas por corrigir:\n"+strings.Join(problems, "\n")+SubmittedText(text))
		return
	}

	// Acrescentar os espaços à volta do "|" pode fazer com que o texto passe o limite do formulário
	content := sectionHeader(key) + "\n" + formatLinks(links)
	if excess := textLength(content) - maxMessageContent; excess > 0 {
		ReplyWarning(e, fmt.Sprintf("Nada foi guardado, porque os links não cabem numa mensagem. Retira pelo menos %d caracteres.", excess)+SubmittedText(text))
		return
	}

	linksMutex.Lock()
	defer linksMutex.Unlock()

	sections, problem := readSections(e.Client(), cfg)
	if problem != "" {
		ReplyError(e, "Nada foi guardado. "+problem+SubmittedText(text))
		return
	}

	current := sections[key]
	channelID := snowflake.MustParse(cfg.LinksChannelID) // já validado pelo readSections
	if formatted := formatLinks(current.Links); linksHash(formatted) != hash {
		logger.Info().Msg("A secção mudou enquanto o formulário esteve aberto.")
		replyWithText(e, ColorWarning,
			"Nada foi guardado, porque esta secção mudou desde que abriste o formulário.\n\n"+currentLinks(e, channelID, current, formatted)+
				"\n\nUsa o `/editar-links` outra vez e junta as tuas alterações.",
			"O teu texto, para copiares", text)
		return
	}
	messageID, err := saveLinks(e.Client(), channelID, current, content)
	if err != nil {
		logger.Error().Err(err).Msg("Erro ao guardar os links.")
		ReplyError(e, fmt.Sprintf("Nada foi guardado. Verifica se o bot pode enviar mensagens em <#%s>.", channelID)+SubmittedText(text))
		return
	}

	result := fmt.Sprintf("Secção **%s** guardada. [Ver mensagem](%s)", section.Title, linksMessageURL(e, channelID, messageID))
	if current.MessageID != 0 && current.MessageID != messageID {
		result += "\nA mensagem anterior foi escrita por outra pessoa, por isso criei uma nova. A antiga já não conta e pode ser apagada."
	}
	logger.Info().Str("mensagem", messageID.String()).Int("links", len(links)).Msg("Links guardados com sucesso.")
	ReplySuccess(e, result+"\n\nAs cópias já publicadas nos canais só mudam quando usares `/publicar-links`.")
}

// currentLinks explica como está a secção agora
func currentLinks(e Interaction, channelID snowflake.ID, current LinkSection, links string) string {
	if len(current.Links) == 0 {
		return "Agora não tem nenhum link."
	}
	url := linksMessageURL(e, channelID, current.MessageID)
	if textLength(links) > maxMessageContent {
		return "Agora tem mais links do que cabem aqui. [Ver mensagem](" + url + ")"
	}
	return "Está assim agora ([ver mensagem](" + url + ")):\n" + codeBlock(links)
}

// saveLinks escreve a secção no canal de links. A mensagem atual só pode ser editada se for do bot. Se não
// for, criamos uma nova, que passa a contar por ser a mais recente.
func saveLinks(client *bot.Client, channelID snowflake.ID, current LinkSection, content string) (snowflake.ID, error) {
	// Os nomes dos links são texto livre e não devem mencionar ninguém
	mentions := &discord.AllowedMentions{
		Parse: []discord.AllowedMentionType{},
		Roles: []snowflake.ID{},
		Users: []snowflake.ID{},
	}
	flags := discord.MessageFlagSuppressEmbeds

	if current.MessageID != 0 && current.AuthorID == client.ApplicationID {
		_, err := client.Rest.UpdateMessage(channelID, current.MessageID, discord.MessageUpdate{
			Content:         &content,
			Flags:           &flags,
			AllowedMentions: mentions,
		})
		return current.MessageID, err
	}

	message, err := client.Rest.CreateMessage(channelID, discord.MessageCreate{
		Content:         content,
		Flags:           flags,
		AllowedMentions: mentions,
	})
	if err != nil {
		return 0, err
	}
	return message.ID, nil
}

// parseLinksForm lê os links do formulário e explica o que está errado em cada linha. As linhas vazias são ignoradas.
func parseLinksForm(text string) (links []LinkItem, problems []string) {
	failed := 0
	for i, line := range strings.Split(text, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		link, problem := parseLinkLine(line)
		if problem == "" {
			links = append(links, link)
			continue
		}
		failed++
		if failed <= maxLinkErrors {
			problems = append(problems, fmt.Sprintf("- Linha %d: %s", i+1, problem))
		}
	}

	if failed > maxLinkErrors {
		problems = append(problems, fmt.Sprintf("- E mais %d linhas com erros.", failed-maxLinkErrors))
	}
	if failed == 0 && len(links) == 0 {
		problems = append(problems, "- O formulário não tem nenhum link.")
	}
	return links, problems
}

// parseLinkLine valida uma linha "Nome | https://...". O problema fica vazio se estiver correta.
func parseLinkLine(line string) (link LinkItem, problem string) {
	link, ok := splitLinkLine(line)
	if !ok {
		return link, "falta o `|` entre o nome e o endereço."
	}
	if link.Name == "" {
		return link, "falta o nome antes do `|`."
	}
	if link.URL == "" {
		return link, "falta o endereço depois do `|`."
	}

	// O link é mostrado como [nome](endereço), por isso estes caracteres cortavam-no a meio
	if strings.ContainsAny(link.Name, `[]\`) {
		return link, "o nome não pode ter `[`, `]` nem `\\`."
	}
	if strings.ContainsAny(link.URL, `()<>\`) {
		return link, "o endereço não pode ter `(`, `)`, `<`, `>` nem `\\`. Os parênteses podem ser escritos como `%28` e `%29`."
	}
	if strings.ContainsFunc(link.URL, unicode.IsSpace) {
		return link, "o endereço não pode ter espaços."
	}

	address, err := url.Parse(link.URL)
	if err != nil || (address.Scheme != "http" && address.Scheme != "https") || address.Hostname() == "" {
		return link, "o endereço tem de ser completo e começar por `https://` ou `http://`."
	}
	return link, ""
}
