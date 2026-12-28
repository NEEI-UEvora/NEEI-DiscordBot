# Diagnóstico

Começa por `/estado`, que mostra a latência, desde quando o bot está ligado e as variáveis em falta. Se o bot não responder, vê os logs.

Num arranque normal aparecem estas duas linhas:

```text
Bot iniciado com sucesso!
Comandos carregados com sucesso!
```

## O bot não arranca

| O que vês nos logs | O que fazer |
| --- | --- |
| `TOKEN vazio` | Preenche o `TOKEN` no `local.env`. Confirma também que o ficheiro está na raiz do projeto e que é daí que corres o bot |
| `Falha ao iniciar websocket do bot` | O Discord recusou a ligação. Confirma o token e o acesso à Internet |
| `Falha ao carregar comandos` | O bot ligou-se, mas não registou os comandos. Lê o erro na mesma linha e reinicia-o |
| `Ligação ao Discord perdida` | O bot não conseguiu voltar a ligar-se. Se aparecer sempre, confirma se o token foi substituído |

## Comandos

| Sintoma | Causa provável |
| --- | --- |
| Os comandos não aparecem no Discord | O convite não tinha o scope `applications.commands`, ou a app do Discord ainda não atualizou a lista. Reinicia a app |
| `Acesso restrito aos cargos autorizados` | A pessoa não tem nenhum dos cargos do comando, ou a variável do cargo está vazia ou com o ID errado |
| `A aplicação não respondeu` | O bot está parado, ou o handler não respondeu em 3 segundos |
| Os comandos de outra versão aparecem ou desaparecem | Há outra cópia do bot ligada com o mesmo token. Cada uma substitui a lista de comandos quando arranca |

## Permissões e cargos

| Sintoma | O que verificar |
| --- | --- |
| `O bot não tem permissão para isto` | Nas definições do servidor, arrasta o cargo do bot para cima dos cargos que ele tem de moderar |
| `Não podes fazer isto a um membro com um cargo igual ou superior ao teu` | É o comportamento esperado. Pede a alguém com um cargo mais alto |
| O `/limpar` diz que não encontrou mensagens | O bot precisa de ler o histórico desse canal |
| O `@here` dos tickets não avisa ninguém | O bot precisa da permissão para mencionar `@everyone`, `@here` e todos os cargos |

A lista completa de permissões está no [README](../../README.md#1-criar-o-bot-de-testes). As permissões de um canal podem sobrepor-se às do servidor.

## Links, tickets e canal proibido

| Sintoma | O que verificar |
| --- | --- |
| `Nenhuma secção encontrada` | O canal `LINKS_CHANNEL_ID` tem de ter mensagens no [formato certo](../../README.md#canal-de-links). Se tiver, falta ativar o **Message Content Intent**: sem ele, o bot recebe as mensagens sem texto |
| Uma secção deixou de aparecer | A mensagem foi apagada, não tem nenhum link válido ou já não está entre as últimas 20 do canal |
| O alerta do canal proibido não mostra a mensagem | Falta ativar o **Message Content Intent** |
| Ninguém é silenciado no canal proibido | `FORBIDDEN_CHANNEL_ID` está vazio, ou a pessoa tem um cargo que pode escrever lá |
| Os castigos não aparecem no canal da equipa | `LOG_CHANNEL_ID` está vazio, ou o bot não pode escrever nesse canal. Nesse caso, os logs têm `Erro ao publicar no canal de registo` |

Depois de mudares o `local.env`, reinicia o bot. Ele só lê a configuração quando arranca.

Se não encontrares a causa, [abre uma issue](../../ISSUES.md) com o comando, o que aconteceu e as linhas relevantes dos logs. Retira primeiro nomes, IDs e tokens.

[Índice da documentação](../README.md)
