# Arquitetura

O bot é um único programa em Go. Recebe os eventos do Discord por uma ligação permanente (o *gateway*) e responde com pedidos HTTP à API REST, através da biblioteca [disgo](https://github.com/disgoorg/disgo). Não tem base de dados nem abre portas.

## Organização do código

| Caminho | O que contém |
| --- | --- |
| `cmd/neei-discordbot/` | O `main`: arranca e para o bot |
| `internal/config/` | Lê e valida o `local.env` e as variáveis de ambiente |
| `internal/bot/` | Ligação ao Discord, encaminhamento dos eventos, tickets e canal proibido |
| `internal/commands/` | Um ficheiro por comando, o registo dos comandos e as funções de resposta e de castigo |
| `internal/moderation/` | Regras que não dependem do Discord: ler durações e comparar cargos |
| `internal/queue/` | Fila onde os comandos esperam a sua vez |
| `internal/pending/` e `internal/recent/` | Memória temporária: bans por confirmar e mensagens recentes |
| `internal/discordtest/` | Discord simulado para os testes |
| `docker/` | Imagem e ficheiros Compose para desenvolvimento |
| `deploy/` | Ficheiro Compose para produção |

## Arranque

1. O `main` lê a configuração. Sem `TOKEN`, o bot termina.
2. Cada comando registou-se na sua função `init()`. O `InitCommands` cria-os agora com a configuração, porque é ela que diz que cargos os podem usar.
3. O bot liga-se ao Discord e envia a lista completa de comandos num só pedido. O Discord remove os que já não estiverem na lista.
4. Se houver um canal proibido, publica lá o aviso, caso ainda não exista.

Ao receber `Ctrl+C` ou um pedido de paragem do Docker, o bot fecha a ligação e termina. Espera no máximo 5 segundos.

## O percurso de um comando

```mermaid
flowchart TD
    A[Alguém usa um comando] --> B{Ainda em cooldown?}
    B -->|Sim| R[Resposta só para a pessoa]
    B -->|Não| C{Tem um dos cargos?}
    C -->|Não| R
    C -->|Sim| D{OpensModal?}
    D -->|Sim| E[O handler responde logo]
    D -->|Não| F[O bot confirma a interação]
    F --> G[Fila]
    G --> H[O handler edita a resposta]
```

O Discord só espera 3 segundos pela primeira resposta. Por isso, o bot confirma a interação antes de pôr o comando na fila, e o handler edita depois essa resposta. Um formulário tem de ser a primeira resposta, por isso os comandos com `OpensModal` não passam pela fila.

A fila executa um comando de cada vez, no máximo 20 por segundo, e guarda até 100 em espera. Se um handler falhar com um *panic*, a fila apanha-o, avisa a pessoa e continua.

## Botões, menus e formulários

Cada botão, menu ou formulário tem um `CustomID`, com o formato `nome` ou `nome:argumento`. O nome escolhe o handler, registado com `AddComponent` ou `AddModal`, e o argumento chega ao handler como texto. Por exemplo, `ban_confirmar:123` chama o handler do ban com o argumento `123`.

Estes eventos não passam pela fila nem pela verificação de cargos. Se a ação for restrita, o handler tem de chamar `HasRole`, mesmo que o comando que mostrou o botão já o tenha feito: a pessoa pode ter perdido o cargo entretanto.

As mensagens antigas ficam no Discord com os seus botões. Se mudares um `CustomID`, os botões já publicados, como o **Criar Ticket**, deixam de funcionar.

## Onde ficam os dados

O bot não escreve nada em disco. O que tem de durar fica no próprio Discord:

| Dados | Onde estão |
| --- | --- |
| Links | Mensagens do canal `LINKS_CHANNEL_ID` |
| Quem abriu um ticket | Tópico do canal do ticket |
| Cópias dos tickets | Canal `TICKET_LOG_CHANNEL_ID` |
| Castigos | Canal `LOG_CHANNEL_ID` e registo de auditoria |

O resto está em memória e perde-se quando o bot reinicia:

| Dados | Duração |
| --- | --- |
| Cooldowns | Até 10 minutos |
| Bans por confirmar | 5 minutos |
| Mensagens recentes de cada pessoa, para o canal proibido | 10 minutos, até 100 por pessoa. Só guarda os IDs, não o texto |
| Alertas do canal proibido já tratados | 24 horas |

Isto só funciona com uma instância do bot. Duas cópias ligadas com o mesmo token recebem os mesmos eventos e não partilham esta memória.

## Falhas de ligação

O disgo volta a ligar-se sozinho quando a ligação cai e respeita os limites de pedidos do Discord. O bot repete até 3 vezes os pedidos que recebem um erro 502. Se o disgo desistir de se ligar, o bot termina com erro, para o Docker o reiniciar.

[Índice da documentação](../README.md)
