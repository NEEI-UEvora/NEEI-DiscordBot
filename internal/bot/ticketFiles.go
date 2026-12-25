package bot

import (
	"NEEI-DiscordBot/internal/commands"
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/disgoorg/disgo/discord"
	"github.com/rs/zerolog/log"
)

// Limites do Discord para os ficheiros de uma mensagem. Um pedido pode ter 25 MiB, mas o texto também conta.
const (
	maxFileSize       = 20 << 20
	maxFilesSize      = 24 << 20
	maxFilesInMessage = 10
)

const (
	// maxListedFiles e maxListedName são o que mostramos dos ficheiros que falharam, para caberem num embed
	maxListedFiles = 30
	maxListedName  = 60
)

// attachmentHosts são os endereços onde o Discord guarda os ficheiros das mensagens
var attachmentHosts = []string{"cdn.discordapp.com", "media.discordapp.net"}

// attachmentClient descarrega os ficheiros dos tickets. Não segue redirecionamentos, para nunca sair do Discord.
var attachmentClient = &http.Client{
	Timeout:       time.Minute,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// filesMutex deixa copiar os ficheiros de um só ticket de cada vez, para limitar a memória usada
var filesMutex sync.Mutex

// numberAttachments numera os ficheiros a partir de first e devolve-os. O número distingue os que têm o mesmo
// nome, como as imagens coladas, e aparece também na conversa.
func numberAttachments(messages []discord.Message, first int) []discord.Attachment {
	var all []discord.Attachment
	number := func(attachments []discord.Attachment) {
		for i := range attachments {
			attachments[i].Filename = fmt.Sprintf("%d-%s", first+len(all), cleanFilename(attachments[i].Filename))
			all = append(all, attachments[i])
		}
	}
	for _, m := range messages {
		number(m.Attachments)
		for _, forwarded := range m.MessageSnapshots {
			number(forwarded.Message.Attachments)
		}
	}
	return all
}

// cleanFilename retira o que estragava o cabeçalho do envio ou a lista mostrada à pessoa
func cleanFilename(name string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || strings.ContainsRune("\"\\/`", r) {
			return '_'
		}
		return r
	}, name)
}

// copyFiles envia os ficheiros para o canal da equipa e devolve os que falharam, com a razão
func (c *ticketCopy) copyFiles(attachments []discord.Attachment) (failed []string) {
	filesMutex.Lock()
	defer filesMutex.Unlock()

	fail := func(name, reason string) {
		if runes := []rune(name); len(runes) > maxListedName {
			name = string(runes[:maxListedName]) + "…"
		}
		failed = append(failed, fmt.Sprintf("- `%s`: %s", name, reason))
	}

	var batch []*discord.File
	size := 0
	send := func() {
		if len(batch) == 0 {
			return
		}
		err := c.post(discord.MessageCreate{Content: "Ficheiros do ticket `" + c.ticket.Name() + "`", Files: batch})
		if err != nil {
			for _, file := range batch {
				fail(file.Name, "o Discord recusou a cópia")
			}
		}
		batch, size = nil, 0
	}

	for _, attachment := range attachments {
		if attachment.Size > maxFileSize {
			fail(attachment.Filename, fmt.Sprintf("tem mais de %d MiB", maxFileSize>>20))
			continue
		}
		if len(batch) == maxFilesInMessage || size+attachment.Size > maxFilesSize {
			send()
		}
		content, err := downloadAttachment(attachment)
		if err != nil {
			log.Error().Err(err).Str("component", "closeTicket").Str("ficheiro", attachment.Filename).Msg("Erro ao descarregar um ficheiro do ticket.")
			fail(attachment.Filename, "não foi possível descarregar")
			continue
		}
		batch = append(batch, discord.NewFile(attachment.Filename, "", bytes.NewReader(content)))
		size += len(content)
	}
	send()
	return failed
}

// downloadAttachment lê um ficheiro do Discord, sem nunca guardar mais do que o tamanho anunciado
func downloadAttachment(attachment discord.Attachment) ([]byte, error) {
	address, err := url.Parse(attachment.URL)
	if err != nil {
		return nil, err
	}
	if address.Scheme != "https" || !slices.Contains(attachmentHosts, address.Host) {
		return nil, fmt.Errorf("o endereço não é do Discord: %s", address.Host)
	}

	res, err := attachmentClient.Get(address.String())
	if err != nil {
		return nil, err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("resposta inesperada: %s", res.Status)
	}

	content, err := io.ReadAll(io.LimitReader(res.Body, int64(attachment.Size)+1))
	if err != nil {
		return nil, err
	}
	if len(content) != attachment.Size {
		return nil, errors.New("o tamanho não é o anunciado")
	}
	return content, nil
}

// fileList junta os ficheiros que falharam, sem passar o limite de um embed
func fileList(failed []string) string {
	if extra := len(failed) - maxListedFiles; extra > 0 {
		failed = append(slices.Clone(failed[:maxListedFiles]), fmt.Sprintf("- E mais %d.", extra))
	}
	return strings.Join(failed, "\n")
}

// missingFilesNote regista no canal da equipa os ficheiros que ficaram por copiar
func missingFilesNote(failed []string) discord.MessageCreate {
	return discord.MessageCreate{Embeds: []discord.Embed{{
		Title:       "Ficheiros que não foram copiados",
		Description: fileList(failed),
		Color:       commands.ColorWarning,
	}}}
}
