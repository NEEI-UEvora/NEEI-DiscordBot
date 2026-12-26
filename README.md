# NEEI Discord Bot

Bot do servidor de Discord do Núcleo de Estudantes de Engenharia Informática da Universidade de Évora (NEEI-UÉ). Trata da moderação, dos tickets de apoio e da partilha de links úteis. Está escrito em Go, com a biblioteca [disgo](https://github.com/disgoorg/disgo).

## O que o bot faz

### Comandos

| Comando | O que faz | Quem pode usar |
|---------|-----------|----------------|
| `/links` | Mostra os links úteis do NEEI, com um menu para escolher a secção | Toda a gente |
| `/publicar-links` | Publica uma secção de links num canal, ou atualiza a que o bot já lá publicou, se estiver nas últimas 50 mensagens | `ROLE_DEV`, `ROLE_DIRECAO`, `ROLE_PRESI_DEPTEC` |
| `/editar-links` | Abre um formulário para mudar os links de uma secção | `ROLE_DEV`, `ROLE_DIRECAO`, `ROLE_PRESI_DEPTEC` |
| `/timeout` | Silencia um membro durante o tempo indicado (`20s`, `15m`, `1h`, `7d`), até 28 dias | `ROLE_DEV`, `ROLE_DIRECAO`, `ROLE_PRESI_DEPTEC`, `ROLE_DEPAPE` |
| `/retirar-timeout` | Retira o silêncio de um membro antes do fim | `ROLE_DEV`, `ROLE_DIRECAO`, `ROLE_PRESI_DEPTEC`, `ROLE_DEPAPE` |
| `/limpar` | Apaga as últimas mensagens do canal onde o usas, até 100. As que têm mais de 14 dias ficam, porque o Discord não deixa os bots limpá-las | `ROLE_DEV`, `ROLE_DIRECAO`, `ROLE_PRESI_DEPTEC`, `ROLE_DEPAPE` |
| `/kick` | Expulsa um membro, que pode voltar com um novo convite | `ROLE_DEV`, `ROLE_DIRECAO`, `ROLE_PRESI_APE`, `ROLE_PRESI_DEPTEC` |
| `/ban` | Bane um membro, depois de confirmares, e apaga as mensagens recentes dele se quiseres (`30m`, `24h`, `7d`), até 7 dias | `ROLE_DEV`, `ROLE_DIRECAO`, `ROLE_PRESI_APE`, `ROLE_PRESI_DEPTEC` |
| `/ticketheader` | Abre um formulário e publica no canal a mensagem com o botão para criar tickets | `ROLE_DEV`, `ROLE_DIRECAO`, `ROLE_PRESI_APE`, `ROLE_PRESI_DEPTEC` |
| `/echo` | Envia no canal o texto que escreveres. Sem texto, abre um formulário para criar uma mensagem com título e cor, que podes ver antes de publicar | `ROLE_DEV`, `ROLE_DIRECAO`, `ROLE_PRESI_DEPTEC`, `ROLE_VICE_PRESI_DEPTEC` |
| `/estado` | Mostra a latência, desde quando o bot está ligado e as configurações em falta | `ROLE_DEV`, `ROLE_DIRECAO` |

Os nomes na última coluna são as variáveis onde se guarda o ID de cada cargo. Basta ter um dos cargos indicados.

O `/timeout`, o `/retirar-timeout`, o `/kick` e o `/ban` só funcionam com membros cujo cargo mais alto esteja abaixo do teu. O cargo do bot também tem de estar acima do deles.

### Registo da moderação

O bot avisa por mensagem privada quem é silenciado, expulso ou banido, com a razão. Com `LOG_CHANNEL_ID` preenchido, também publica cada castigo nesse canal, com o membro, o moderador e a razão, e cada utilização do `/limpar`, com o canal, o moderador e o número de mensagens. Dá acesso ao canal só à equipa.

### Tickets

Quem carrega em **Criar Ticket** escolhe o assunto, descreve o problema e o bot abre um canal privado. Esse canal só é visível para quem pediu ajuda, para os cargos `ROLE_DEV`, `ROLE_DIRECAO`, `ROLE_PRESI_APE` e `ROLE_VICE_PRESI_APE` e para os administradores do servidor. O bot avisa lá com `@here` quem o pode ver e está online, e menciona os cargos do Apoio ao Estudante, que são avisados mesmo offline. Cada pessoa pode ter um ticket aberto por categoria de canais. O botão **Fechar Ticket** pede confirmação e apaga o canal e as mensagens.

Com `TICKET_LOG_CHANNEL_ID` preenchido, o bot guarda nesse canal uma cópia do ticket antes de o apagar, com a conversa em texto e os ficheiros enviados. Só são copiadas as 1000 mensagens mais recentes. Se não conseguir copiar algum ficheiro, por exemplo por ter mais de 20 MiB, o bot diz qual é e só fecha o ticket se confirmares. Os tickets podem ter dados pessoais, por isso decide primeiro quem pode ver o canal e durante quanto tempo guardam as cópias.

### Canal proibido

O bot apaga as mensagens enviadas no canal `FORBIDDEN_CHANNEL_ID` e silencia quem as enviou durante `AUTO_MUTE_DURATION` minutos. Serve para travar contas de spam. Quem tem o cargo `ROLE_NEEI`, ou pode usar o `/timeout`, pode escrever lá sem ser silenciado.

O bot apaga também o que essa pessoa enviou nos outros canais nos últimos 10 minutos. Com `LOG_CHANNEL_ID` preenchido, avisa a equipa nesse canal, com botões para banir, expulsar ou retirar o silêncio. As mensagens em tópicos do canal proibido também contam. Quando arranca, publica no canal proibido um aviso para ninguém lá escrever, se ainda não houver um.

## Correr o bot no teu computador

Precisas de [Go](https://go.dev/doc/install) 1.26 ou mais recente, ou de [Docker](https://docs.docker.com/get-started/get-docker/) com o Compose. Precisas também de um servidor de Discord para testes, onde possas adicionar bots.

### 1. Criar o bot de testes

1. Cria uma aplicação no [Discord Developer Portal](https://discord.com/developers/applications).
2. Na página **Bot**, gera o token e guarda-o. Quem tiver o token controla o bot, por isso não o partilhes.
3. Na mesma página, ativa **Message Content Intent**. Sem isto, o bot não consegue ler os links do canal de links nem copiar os tickets, e os alertas do canal proibido não mostram o que foi escrito.
4. Em **OAuth2**, cria um convite com os scopes `bot` e `applications.commands` e adiciona o bot ao servidor de testes.

O bot precisa destas permissões no servidor:

| Permissão | Para que serve |
|-----------|----------------|
| Ver canais, enviar mensagens, inserir links, anexar ficheiros e ler o histórico | Comandos, links, tickets e registos |
| Gerir canais | Criar e fechar tickets |
| Criar tópicos públicos e privados | Impedir tópicos nos tickets, porque o que lá fosse escrito não era copiado |
| Gerir mensagens, em todos os canais | `/limpar` e apagar o que enviou quem escreve no canal proibido |
| Mencionar `@everyone`, `@here` e todos os cargos | Avisar a equipa quando abre um ticket |
| Expulsar membros, banir membros e silenciar membros | `/kick`, `/ban`, `/timeout`, `/retirar-timeout` e canal proibido |

### 2. Criar o `local.env`

Clona o repositório e cria um ficheiro `local.env` na raiz do projeto:

```bash
git clone https://github.com/NEEI-UEvora/NEEI-DiscordBot.git
cd NEEI-DiscordBot
```

```env
TOKEN=coloca_aqui_o_token
ROLE_DEV=123456789012345678
```

Com estas duas variáveis, o bot arranca e quem tiver o cargo `ROLE_DEV` tem acesso a todos os comandos. Os links e os tickets precisam de [mais variáveis](#configuração). Para obteres um ID, ativa o modo de programador nas definições do Discord, carrega com o botão direito no cargo ou canal e escolhe **Copiar ID**.

O Git ignora o `local.env`, por isso o token não vai parar a um commit.

### 3. Arrancar

Com Go:

```bash
go run cmd/neei-discordbot/main.go
```

Ou com Docker, que compila a imagem a partir do teu código:

```bash
make up
```

O `make up` ocupa o terminal e mostra os logs. Para o parar, usa `Ctrl+C`. Para remover também o container, corre `make down`.

Quando vires `Bot iniciado com sucesso!` e `Comandos carregados com sucesso!` nos logs, experimenta `/estado` no servidor de testes.

<details>
<summary>Usar Docker sem o <code>make</code></summary>

```bash
docker build -f docker/Dockerfile -t neei-bot .
docker run --name neei-bot -v "$(pwd)/local.env:/root/local.env" neei-bot
```

Para remover o container:

```bash
docker rm -f neei-bot
```

</details>

## Configuração

O bot lê o `local.env` e as variáveis de ambiente. Se a mesma variável existir nos dois sítios, vale a variável de ambiente. Só o `TOKEN` é obrigatório para arrancar, mas algumas funcionalidades precisam de outras variáveis.

| Variável | Para que serve |
|----------|----------------|
| `TOKEN` | Token do bot |
| `ROLE_DEV` | Cargo de desenvolvimento, com acesso a todos os comandos e aos tickets |
| `ROLE_DIRECAO` | Cargo da direção, com acesso a todos os comandos e aos tickets |
| `ROLE_NEEI` | Cargo dos membros do NEEI, que podem escrever no canal proibido |
| `ROLE_DEPAPE` | Departamento de Apoio ao Estudante (`/timeout`, `/retirar-timeout` e `/limpar`) |
| `ROLE_PRESI_APE` | Presidente do Apoio ao Estudante (`/kick`, `/ban`, `/ticketheader` e tickets) |
| `ROLE_VICE_PRESI_APE` | Vice-presidente do Apoio ao Estudante (tickets) |
| `ROLE_PRESI_DEPTEC` | Presidente do Departamento Tecnológico (todos os comandos menos `/estado`) |
| `ROLE_VICE_PRESI_DEPTEC` | Vice-presidente do Departamento Tecnológico (`/echo`) |
| `FORBIDDEN_CHANNEL_ID` | Canal proibido. Sem esta variável, a funcionalidade fica desligada |
| `AUTO_MUTE_DURATION` | Minutos de silêncio para quem escreve no canal proibido. Sem um valor válido, são 60 |
| `LINKS_CHANNEL_ID` | Canal de onde o bot lê os links para `/links` e `/publicar-links`, e onde o `/editar-links` os guarda |
| `LOG_CHANNEL_ID` | Canal da equipa onde o bot publica os castigos, os usos do `/limpar` e os alertas do canal proibido. É opcional |
| `TICKET_LOG_CHANNEL_ID` | Canal da equipa onde o bot guarda uma cópia dos tickets fechados. É opcional |

O bot dá acesso aos tickets aos cargos `ROLE_DEV`, `ROLE_DIRECAO`, `ROLE_PRESI_APE` e `ROLE_VICE_PRESI_APE` que estiverem preenchidos.

<details>
<summary>Variáveis reservadas para funcionalidades futuras</summary>

- `SERVER_ID`
- `ROLE_DEPTEC`, `ROLE_DEPIMG`, `ROLE_DEPEV`, `ROLE_DEPASSEMBLEIA`, `ROLE_DEPFISCAL`
- `ROLE_PRESI_IMG`, `ROLE_PRESI_EV`, `ROLE_PRESI_ASSEMBLEIA`, `ROLE_PRESI_FISCAL`
- `ROLE_VICE_PRESI_IMG`, `ROLE_VICE_PRESI_EV`, `ROLE_VICE_PRESI_ASSEMBLEIA`, `ROLE_VICE_PRESI_FISCAL`

</details>

### Canal de links

O bot lê as últimas 20 mensagens do canal `LINKS_CHANNEL_ID`. Cada mensagem é uma secção e tem este formato:

```text
SECCAO: links-uteis
Nome do link | https://exemplo.pt
Nome de outro link | https://exemplo.pt/outro
```

As secções aceites são `links-uteis`, `drives-resumos`, `genericos` e `redes-sociais`. Se houver duas mensagens para a mesma secção, conta a mais recente. O `/editar-links` escreve estas mensagens por ti.

## Produção

Em produção, o bot corre a partir da imagem publicada em cada versão, sem uma cópia do código no servidor. A pasta do servidor só precisa do [`deploy/compose.yml`](deploy/compose.yml) e de um `local.env`. Dentro dela:

```bash
docker compose up -d     # arrancar
docker compose logs -f   # ver os logs
docker compose down      # parar
```

O Watchtower do site do NEEI vigia a imagem e instala as versões novas. O processo para publicar uma versão está no [guia de contribuição](CONTRIBUTING.md#publicar-uma-versão).

## Documentação

Os [guias](docs/README.md) explicam como a equipa usa a moderação, os tickets e os links, como o código está organizado, como funcionam os testes e o que verificar quando algo falha.

## Contribuir

Lê o [guia de contribuição](CONTRIBUTING.md) antes de abrires um pull request. Para comunicares um erro ou sugerires uma funcionalidade, segue a [política de issues](ISSUES.md). As falhas de segurança são comunicadas em privado, como explica a [política de segurança](SECURITY.md).

## Licença

Copyright (c) dos respetivos [contribuidores](https://github.com/NEEI-UEvora/NEEI-DiscordBot/graphs/contributors).

Este programa é software livre, distribuído nos termos da GNU Affero General Public License, versão 3 ou (à tua escolha) qualquer versão posterior, e sem qualquer garantia. O texto completo está em [LICENSE](LICENSE).
