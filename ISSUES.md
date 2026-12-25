# Política de issues

As [issues](https://github.com/NEEI-UEvora/NEEI-DiscordBot/issues) servem para erros do bot, sugestões e melhorias à documentação.

## Onde pedir ajuda

| Situação | Onde |
|----------|------|
| O bot dá erro ou faz algo inesperado | [Comunicar um erro](https://github.com/NEEI-UEvora/NEEI-DiscordBot/issues/new?template=erro.yml) |
| Tens uma ideia para o bot | [Sugerir uma funcionalidade](https://github.com/NEEI-UEvora/NEEI-DiscordBot/issues/new?template=funcionalidade.yml) |
| Tens uma dúvida sobre o código ou a documentação | [Issue em branco](https://github.com/NEEI-UEvora/NEEI-DiscordBot/issues/new) |
| Encontraste uma falha de segurança | Em privado, de acordo com a [política de segurança](SECURITY.md) |
| Precisas de ajuda no servidor ou queres falar de um membro | Ticket no Discord do NEEI |

## Antes de abrires uma issue

1. Procura nas issues abertas e fechadas. Se já existir uma igual, comenta nela com o que souberes a mais.
2. Abre uma issue por problema. Dois erros diferentes são duas issues.
3. Retira os dados privados. As issues são públicas: não coloques tokens, o conteúdo de tickets, nem nomes ou capturas de ecrã de outras pessoas.

Escreve de preferência em português.

## O que escrever

Para um erro, diz que comando usaste, o que esperavas, o que aconteceu e como repetir o problema. "O `/links` não funciona" obriga-nos a perguntar o resto. "O `/links` mostra a primeira secção, mas escolher outra no menu não faz nada" já nos diz por onde começar.

Para uma sugestão, começa pelo problema que queres resolver e só depois descreve a solução. Pode haver uma forma mais simples de lá chegar.

## Como tratamos as issues

Quem mantém o projeto lê a issue e atribui-lhe uma label:

| Label | Significado |
|-------|-------------|
| `bug` | Erro |
| `enhancement` | Funcionalidade nova ou melhoria |
| `documentation` | Documentação |
| `question` | Dúvida, ou falta informação para avançar |
| `good first issue` | Boa para a primeira contribuição |
| `help wanted` | Procuramos alguém que a resolva |
| `duplicate` | Já existe outra issue igual |
| `invalid` | Não é um problema do bot |
| `wontfix` | Decidimos não avançar |

O projeto é mantido por estudantes e não há prazo de resposta. Os erros que afetam a moderação ou os tickets têm prioridade sobre as sugestões.

## Quando fechamos uma issue

Uma issue fecha quando o pull request que a resolve entra na `main`. A correção só chega ao servidor na versão seguinte do bot.

Também a fechamos se for duplicada, se não for um problema do bot, se decidirmos não avançar ou se faltar informação e ninguém responder ao nosso pedido. Dizemos sempre o motivo. Se tiveres informação nova, comenta e reabrimos.

## Resolver uma issue

Comenta que queres tratar dela e segue o [guia de contribuição](CONTRIBUTING.md). Se deixares de ter tempo, avisa na issue para que outra pessoa possa continuar.

## Respeito

Critica ideias e código, não pessoas. Podemos editar, esconder ou bloquear comentários com insultos, spam ou dados pessoais.
