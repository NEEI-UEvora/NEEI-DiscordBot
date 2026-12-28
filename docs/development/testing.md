# Testes

## Correr os testes

Na raiz do repositório:

```bash
go test ./...
```

Os testes não precisam de token, de Docker nem de um servidor de Discord. Para correres só alguns, indica o package e o nome:

```bash
go test ./internal/commands/tests -run Limpar -v
```

O GitHub corre-os com `-race`, que deteta duas goroutines a mexer nos mesmos dados sem proteção. Usa essa opção se mudares código com mutexes, a fila ou o canal proibido. Precisa de um compilador de C instalado:

```bash
go test -race ./...
```

As outras verificações estão no [guia de contribuição](../../CONTRIBUTING.md#4-validar-no-teu-computador).

## Onde ficam

Os testes dos comandos estão em `internal/commands/tests/`. Os dos outros packages estão ao lado do código que testam.

## O Discord simulado

O package `internal/discordtest` cria um servidor HTTP local que faz de Discord. O teste segue quatro passos:

1. **Criar** o servidor com `discordtest.New(t)`.
2. **Preparar** as respostas com `Respond`. Um pedido sem resposta definida recebe `{}`.
3. **Criar o evento** a partir do JSON que o Discord enviaria e passá-lo ao handler.
4. **Verificar** com `Find` ou `Requests` que pedidos o bot fez.

Por exemplo, para simular um canal que o bot não pode ler:

```go
s := discordtest.New(t)
s.Respond("GET", "/channels/123/messages", 403, `{"code": 50001, "message": "Missing Access"}`)
```

| Função | Evento que cria |
| --- | --- |
| `SlashCommand` | Alguém usou um comando |
| `Component` | Alguém carregou num botão ou escolheu uma opção de um menu |
| `Modal` | Alguém enviou um formulário |
| `GuildMessage` | Alguém escreveu num canal |

Para testares uma mudança a meio, por exemplo uma mensagem que chega enquanto o ticket é copiado, usa `After`. O [`limpar_test.go`](../../internal/commands/tests/limpar_test.go) é um exemplo completo de um comando.

## Testar no Discord

O servidor simulado aceita pedidos que o Discord verdadeiro recusaria. Antes de pedires revisão, experimenta a alteração num servidor de testes, com um [bot de testes](../../README.md#1-criar-o-bot-de-testes).

Se mexeres na moderação, precisas de uma segunda conta, porque não te podes castigar a ti próprio. Experimenta também com o cargo dessa conta acima do cargo do bot, para veres a recusa.

[Índice da documentação](../README.md)
