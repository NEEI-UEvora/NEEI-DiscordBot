# Links e anúncios

## Como funcionam os links

Os links estão guardados em mensagens do Discord, no canal definido em `LINKS_CHANNEL_ID`. Há uma mensagem por secção, no [formato descrito no README](../../README.md#canal-de-links).

| Comando | O que faz |
| --- | --- |
| `/links` | Lê o canal e mostra os links a quem usou o comando |
| `/editar-links` | Muda os links guardados no canal |
| `/publicar-links` | Copia uma secção para outro canal, à vista de todos |

O `/links` lê o canal sempre que é usado, por isso mostra logo as alterações. As cópias publicadas só mudam quando usas `/publicar-links` outra vez.

## Mudar os links de uma secção

1. Usa `/editar-links` e escolhe a secção.
2. No formulário, escreve um link por linha: `Nome do link | https://exemplo.pt`. Para retirares um link, apaga a linha.
3. Se a secção estiver publicada noutros canais, usa `/publicar-links` em cada um para atualizares a cópia.

Se houver linhas erradas, o bot diz quais são, não guarda nada e devolve-te o texto. Faz o mesmo se outra pessoa tiver mudado a secção enquanto tinhas o formulário aberto.

Todos os links de uma secção têm de caber numa mensagem do Discord, que aceita 2000 caracteres.

O bot só consegue editar as mensagens dele. Se a secção tiver sido escrita por uma pessoa, cria uma mensagem nova, que passa a contar, e a antiga pode ser apagada.

Mantém o canal de links só para isto. O bot lê apenas as últimas 20 mensagens, e uma secção que fique para trás deixa de aparecer.

## Publicar uma secção

```text
/publicar-links secao:Links Úteis canal:#links
```

Se o bot já tiver publicado essa secção no canal, atualiza a mensagem em vez de criar outra. Só procura nas últimas 50 mensagens.

## Acrescentar uma secção

As secções estão definidas no código, na lista `Sections` de [`links_data.go`](../../internal/commands/links_data.go). É o único sítio a mudar. Depois de a versão nova estar instalada, usa `/editar-links` para lhe dares links.

## Publicar um anúncio

- **Mensagem simples:** `/echo texto:Bom dia!` envia o texto no canal onde estás.
- **Anúncio com título e cor:** usa `/echo` sem texto. Preenche o formulário, revê a pré-visualização e carrega em **Publicar**.

O `/echo` só menciona `@everyone`, `@here` ou um cargo que não seja mencionável por todos se tu próprio tiveres permissão para o fazer. As menções dentro de um anúncio com formulário não notificam ninguém.

[Índice da documentação](../README.md)
