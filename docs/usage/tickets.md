# Tickets

Um ticket é um canal privado entre quem pede ajuda e a equipa.

## Abrir os tickets no servidor

1. Num canal de texto, usa `/ticketheader`. O comando não funciona em tópicos.
2. Revê o título e o texto do formulário, que já vêm preenchidos, e envia-o.
3. O bot publica a mensagem com o botão **Criar Ticket**.

Os tickets são criados na categoria do canal onde está o botão. Escolhe-a antes de publicares a mensagem.

Para mudares o texto, usa `/ticketheader` outra vez e apaga a mensagem antiga.

## Pedir ajuda

Quem carrega em **Criar Ticket** escolhe um assunto (Ajuda, Sugestão ou Denúncia) e descreve o problema. O bot cria um canal chamado `ticket-` seguido do nome da pessoa.

Cada pessoa pode ter um ticket aberto por categoria. Se já tiver um, tem de o fechar antes de abrir outro.

## Quem vê um ticket

- Quem o abriu.
- Os cargos definidos em `ROLE_DEV`, `ROLE_DIRECAO`, `ROLE_PRESI_APE` e `ROLE_VICE_PRESI_APE`.
- Os administradores do servidor.

Quando o canal é criado, o bot menciona `@here`, quem abriu o ticket e os dois cargos do Apoio ao Estudante. O `@here` só chega a quem vê o canal e está online.

O bot reconhece quem abriu o ticket pelo tópico do canal, por isso não o alteres.

## Fechar um ticket

Qualquer pessoa que veja o ticket pode carregar em **Fechar Ticket**. O bot pede confirmação e depois apaga o canal, sem forma de o recuperar.

Com `TICKET_LOG_CHANNEL_ID` preenchido, o bot guarda primeiro uma cópia nesse canal: um resumo, a conversa num ficheiro de texto e os ficheiros enviados. Só guarda as 1000 mensagens mais recentes.

| O bot diz que… | O que fazer |
| --- | --- |
| Não conseguiu copiar alguns ficheiros | Descarrega os que interessam e carrega em **Fechar sem os ficheiros**. Os ficheiros com mais de 20 MiB nunca são copiados |
| Ainda há pessoas a escrever | Espera que a conversa acabe e tenta outra vez |
| Não consegue ler o texto das mensagens | Pede a quem gere o bot para ativar o **Message Content Intent** no [Discord Developer Portal](https://discord.com/developers/applications) |
| Não conseguiu guardar a cópia | Confirma que o bot pode enviar mensagens e anexar ficheiros no canal das cópias |

Em qualquer destes casos o ticket continua aberto e nada se perde.

As cópias podem ter dados pessoais. Dá acesso ao canal só a quem precisa e apaga as que já não fazem falta.

[Índice da documentação](../README.md)
