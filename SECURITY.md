# Política de segurança

## Comunicar uma vulnerabilidade

Não abras uma issue pública, um pull request nem um ticket no Discord. Até haver correção, a falha pode ser usada contra o servidor.

[Comunica-a em privado no GitHub](https://github.com/NEEI-UEvora/NEEI-DiscordBot/security/advisories/new). Precisas de uma conta no GitHub, e só tu e quem mantém o projeto conseguem ler o que escreveres.

Inclui, se conseguires:

- o que alguém pode fazer com a falha;
- os passos para a reproduzir;
- a versão do bot ou o commit onde a encontraste;
- uma ideia de correção, se tiveres.

Testa apenas num servidor teu, com um bot teu. Não experimentes a falha no servidor do NEEI nem abras dados de outras pessoas.

## O que acontece depois

Quem mantém o projeto responde no próprio relatório, confirma a falha e prepara a correção em privado. O bot é mantido por estudantes, por isso não prometemos um prazo. Quando a versão corrigida estiver em produção, podemos publicar um aviso com o teu nome, se quiseres ser identificado.

Pedimos-te que não divulgues a falha antes disso.

## O que conta como vulnerabilidade

Por exemplo:

- usar um comando de moderação sem ter o cargo necessário;
- ler ou fechar o ticket de outra pessoa sem ter acesso ao canal;
- obter o token do bot ou outro segredo;
- fazer o bot parar ou agir em nome de outra pessoa.

Se um comando dá erro ou responde mal, mas ninguém ganha acesso ao que não devia, abre uma issue normal, de acordo com a [política de issues](ISSUES.md). As falhas do próprio Discord são comunicadas [ao Discord](https://discord.com/security).

## Versões suportadas

Só a [versão mais recente](https://github.com/NEEI-UEvora/NEEI-DiscordBot/releases/latest) recebe correções. É também a que está em produção.

## Se publicares um token

Quem tiver o token controla o bot. Apagar o commit ou a mensagem não chega, porque o token pode já ter sido copiado.

1. Gera um token novo em **Bot → Reset Token**, no [Discord Developer Portal](https://discord.com/developers/applications). O antigo deixa de funcionar.
2. Atualiza o `local.env` e reinicia o bot.
3. Se for o token de produção e não tiveres acesso à aplicação, avisa logo a direção ou o Departamento Tecnológico do NEEI em privado.

## Verificações automáticas

O GitHub procura vulnerabilidades conhecidas em cada pull request, em cada alteração à `master` e todas as segundas-feiras. O `govulncheck` analisa o código Go e o Trivy analisa a imagem Docker. O Dependabot propõe atualizações das dependências Go e da imagem base todas as semanas, e das GitHub Actions todos os meses.
