# Moderação

Este guia é para a equipa que modera o servidor. Os cargos que podem usar cada comando estão no [README](../../README.md#comandos).

## Antes de castigar alguém

O teu cargo mais alto tem de estar acima do cargo mais alto da pessoa, e o do bot também. Se um dos dois não estiver, o bot recusa o pedido e explica porquê. O dono do servidor está sempre acima de todos.

O bot avisa a pessoa por mensagem privada, com a razão que escreveste. Quem tem as mensagens privadas fechadas não recebe o aviso, mas o castigo aplica-se na mesma. A razão também fica no registo de auditoria do Discord, com o teu nome.

## Silenciar

```text
/timeout membro:@Ana tempo:1h razao:Spam no canal geral
```

O tempo escreve-se com `s`, `m`, `h` e `d`, e podes juntar unidades: `20s`, `15m`, `1h30m` ou `1d12h`. O mínimo é 1 segundo e o máximo 28 dias. A razão é opcional.

O Discord não permite silenciar administradores. Para acabar com o silêncio mais cedo, usa `/retirar-timeout`.

## Expulsar

```text
/kick membro:@Ana razao:Insultos repetidos
```

A pessoa sai logo do servidor, sem confirmação, e pode voltar com um novo convite. A razão é obrigatória.

## Banir

```text
/ban membro:@Ana razao:Conta de spam apagar:24h
```

1. O bot mostra-te quem vai ser banido, a idade da conta, os cargos e a razão.
2. Carrega em **Confirmar** ou **Cancelar**. O pedido expira ao fim de 5 minutos e só tu lhe podes responder.

A opção `apagar` apaga as mensagens que a pessoa enviou nesse período, até 7 dias. Sem ela, as mensagens ficam. Também podes banir quem já saiu do servidor.

O ban não tem prazo. Para o retirar, usa as definições do servidor no Discord. Se queres um castigo temporário, usa o `/timeout`.

## Limpar um canal

```text
/limpar quantidade:20
```

Apaga as últimas mensagens do canal onde usas o comando, de 1 a 100, incluindo as afixadas. As que forem enviadas depois do comando não são apagadas. As que têm mais de 14 dias ficam, porque o Discord não deixa os bots limpá-las.

## Responder a um alerta do canal proibido

Quando alguém escreve no canal proibido, o bot silencia a pessoa, apaga o que ela enviou nos últimos 10 minutos e publica um alerta no canal da equipa. O alerta mostra a mensagem, a idade da conta e quantas mensagens foram apagadas.

| Botão | O que faz | Quem pode usar |
| --- | --- | --- |
| **Banir** | Pede confirmação e bane a pessoa | Quem pode usar o `/ban` |
| **Expulsar** | Expulsa logo, sem confirmação | Quem pode usar o `/kick` |
| **Retirar silêncio** | Serve para enganos: a pessoa volta a poder escrever | Quem pode usar o `/timeout` |

Se o silêncio chega, não precisas de fazer nada. Muitas vezes a conta foi roubada, por isso convém falar com a pessoa antes de a banir.

Depois de alguém tratar do alerta, os botões desaparecem e fica escrito quem fez o quê. Se o silêncio tiver mudado depois do alerta, o botão **Retirar silêncio** não lhe mexe: usa `/retirar-timeout`.

Se o alerta disser que o bot falhou a silenciar ou a apagar mensagens, trata dessa parte à mão. As causas mais comuns estão no [diagnóstico](../development/troubleshooting.md#permissões-e-cargos).

[Índice da documentação](../README.md)
