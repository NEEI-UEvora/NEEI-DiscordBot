# Guia de contribuição

Obrigado por quereres ajudar no bot do NEEI. Este guia explica como propor uma alteração, desde a branch até ao merge, e como criar um comando.

Antes de começares, segue o [README](README.md#correr-o-bot-no-teu-computador) para teres o bot a correr num servidor de testes. Usa sempre um token de testes, nunca o de produção.

## Fluxo de trabalho no GitHub

### 1. Escolher o que fazer

Procura uma [issue aberta](https://github.com/NEEI-UEvora/NEEI-DiscordBot/issues) ou abre uma nova, de acordo com a [política de issues](ISSUES.md). Comenta na issue que vais tratar dela, para que duas pessoas não façam o mesmo trabalho. Uma correção pequena, como uma gralha, pode ir diretamente para um pull request.

### 2. Criar uma branch

Ninguém faz push diretamente para a `main`. Todas as alterações passam por um pull request, a partir de uma branch criada da `main` atualizada:

```bash
git switch main
git pull
git switch -c feat/ping
```

| Prefixo | Quando usar | Exemplo |
|---------|-------------|---------|
| `feat/` | Funcionalidade nova ou melhoria | `feat/ping` |
| `fix/` | Correção de um erro | `fix/typo-ping` |

Se não tens permissão de escrita no repositório, faz um [fork](https://github.com/NEEI-UEvora/NEEI-DiscordBot/fork) e cria a branch lá.

### 3. Fazer commits

Cada commit deve tratar de um só assunto, e a mensagem deve dizer o que mudou. "Corrige o cooldown do /echo" ajuda quem ler o histórico; "alterações" não ajuda.

Antes do commit, confirma com `git status` que não vai nenhum token, `local.env` ou outro ficheiro local. Se um token chegar ao GitHub, segue as instruções da [política de segurança](SECURITY.md#se-publicares-um-token).

### 4. Validar no teu computador

```bash
go fmt ./...
go vet ./...
go test ./...
golangci-lint run ./...
```

O `golangci-lint` [instala-se à parte](https://golangci-lint.run/docs/welcome/install/). Experimenta também o comando no servidor de testes, porque os testes automáticos não se ligam ao Discord.

### 5. Abrir o pull request

Abre o pull request para a `main`. Na descrição, explica o que mudou, porquê e como testaste. Se resolver uma issue, escreve `Closes #12` (com o número certo) para o GitHub a fechar no merge.

Se ainda não acabaste mas queres opiniões, abre-o como rascunho (*draft*).

### 6. Esperar pelas verificações

O GitHub corre estas verificações em cada pull request:

| Verificação | O que confirma |
|-------------|----------------|
| Build & Test | O código compila, está formatado e passa nos testes |
| Lint | O `golangci-lint` não encontra problemas, como erros ignorados |
| Docker Build | A imagem Docker compila |
| Vulnerability Scan | O código do bot não chega a nenhuma função com uma vulnerabilidade conhecida |
| Image Scan | A imagem não tem vulnerabilidades graves ou críticas que já tenham correção |

As três primeiras têm de passar antes do merge.

As duas últimas podem falhar sem culpa do teu código, quando é divulgada uma vulnerabilidade nova numa dependência. Se isso acontecer, diz no pull request qual foi e não a ignores. A correção pode ser feita num pull request à parte.

### 7. Revisão e merge

O pull request precisa da aprovação do coordenador ou do presidente. Ninguém pode aprovar o seu próprio pull request. Responde aos comentários e envia as correções para a mesma branch, que o pull request atualiza-se sozinho.

Depois do merge, apaga a branch.

## Criar um comando

Cada comando vive num ficheiro em `internal/commands/`, no package `commands`. A função `init()` regista-o, por isso não precisas de alterar mais nenhum ficheiro.

Este é um `/ping` completo, em `internal/commands/ping.go`:

```go
package commands

import (
	"NEEI-DiscordBot/internal/config"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
)

func init() {
	AddCommand(func(cfg *config.Config) BotCommand {
		return BotCommand{
			Definition: discord.SlashCommandCreate{
				Name:        "ping",
				Description: "Responde 'Pong!'",
			},
			Handler:       pingHandler,
			RequiredRoles: []string{cfg.RoleDev, cfg.RoleDirecao},
			Cooldown:      5 * time.Second,
			Ephemeral:     true,
		}
	})
}

// pingHandler contém a lógica do comando
func pingHandler(e *events.ApplicationCommandInteractionCreate) {
	EditDeferredResponse(e, "Pong!")
}
```

| Campo | Significado |
|-------|-------------|
| `Definition` | Nome, descrição e opções que aparecem no Discord |
| `Handler` | Função que corre quando alguém usa o comando |
| `RequiredRoles` | Cargos que podem usar o comando. Com `nil`, toda a gente pode |
| `Cooldown` | Tempo que cada pessoa espera até poder repetir o comando, no máximo 10 minutos |
| `Ephemeral` | Com `true`, só quem usou o comando vê a resposta |
| `OpensModal` | Com `true`, o bot não confirma a interação e o handler tem de abrir logo um formulário |
| `Autocomplete` | Função opcional que sugere valores enquanto a pessoa escreve as opções |

O Discord só espera três segundos por uma resposta. Para não perder a interação, o bot confirma-a antes de chamar o teu handler. É por isso que o handler responde com `EditDeferredResponse`. Se usares `e.CreateMessage`, o Discord devolve um erro, porque a interação já foi confirmada.

### Testar o comando

Cada comando tem de ter um teste em `internal/commands/tests/`. Os testes não se ligam ao Discord: para testar o handler, o package `internal/discordtest` simula-o. Para o `/ping`, em `ping_test.go`:

```go
package tests

import (
	"NEEI-DiscordBot/internal/commands"
	"NEEI-DiscordBot/internal/config"
	"slices"
	"testing"
	"time"
)

func TestPingCommand(t *testing.T) {
	cfg := &config.Config{RoleDev: "roledev", RoleDirecao: "roledirecao"}

	for _, newCommand := range commands.ComandosLista {
		cmd := newCommand(cfg)
		if cmd.Definition.Name != "ping" {
			continue
		}

		if cmd.Handler == nil {
			t.Error("O handler do comando é nulo.")
		}
		if want := []string{"roledev", "roledirecao"}; !slices.Equal(cmd.RequiredRoles, want) {
			t.Errorf("Cargos incorretos. Esperado: %v, Encontrado: %v", want, cmd.RequiredRoles)
		}
		if cmd.Cooldown != 5*time.Second {
			t.Errorf("Cooldown incorreto. Esperado: 5s, Encontrado: %s", cmd.Cooldown)
		}
		return
	}

	t.Fatal("O comando 'ping' não foi encontrado.")
}
```

Se o comando tiver opções, testa também o nome, o tipo e a obrigatoriedade de cada uma. O [`ban_test.go`](internal/commands/tests/ban_test.go) mostra como.

## Regras do código

- Formata o código com `go fmt ./...`. A maioria dos editores pode fazê-lo sempre que gravas.
- Usa o logger `zerolog`, que já está no projeto, em vez de `fmt.Println`.
- Mantém em português europeu os comentários do código Go, os logs e as mensagens que o bot envia.
- Se criares uma variável de configuração, acrescenta-a à struct e à lista de `internal/config/config.go`, e à tabela do [README](README.md#configuração).

## Antes de pedires revisão

- [ ] O código está formatado e os testes e o lint passam
- [ ] Experimentei a alteração num servidor de testes
- [ ] O comando novo tem um teste
- [ ] Não há tokens, segredos nem `fmt.Println`
- [ ] Atualizei o README e os [guias](docs/README.md), se mudei comandos, permissões ou configuração
- [ ] A descrição explica o que mudou e porquê

## Publicar uma versão

Esta parte é para quem mantém o projeto e tem permissão de escrita.

1. Confirma que as verificações da `main` passaram, incluindo as de vulnerabilidades.
2. No GitHub, abre **Actions → Create Release → Run workflow** e escolhe a `main`. Com `dry_run` ativo, o workflow corre as verificações e compila a imagem sem publicar nada.
3. O workflow calcula o número da versão a partir da última tag, publica a imagem e só depois cria a tag e a release.

O número sobe uma unidade de cada vez: depois de `v1.0.9` vem `v1.1.0`, e depois de `v1.9.9` vem `v2.0.0`. O servidor segue a tag `latest`, por isso instala a versão nova sem mais nenhum passo.
