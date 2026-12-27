# Segurança

O NotaX guarda cupons fiscais, certificados digitais e senhas de e-mail. Se você encontrou uma falha, obrigado por avisar com cuidado.

## Como avisar

**Não abra uma issue pública.** Use o canal privado do GitHub:

**[Relatar uma falha em particular](https://github.com/dansp89/notax/security/advisories/new)** (é preciso ter conta no GitHub)

Só quem mantém o projeto vê o relato. Se o canal não estiver disponível, abra uma issue pedindo um contato privado, sem descrever a falha.

## O que incluir

- O que a falha permite fazer e quem consegue explorá-la: um visitante, um membro de outro workspace, o contador com um link.
- Os passos para reproduzir.
- O commit ou a versão do aplicativo, e se a instalação é a de desenvolvimento ou a de produção.

Use somente dados fictícios. **Não envie** cupons, certificados, senhas, o arquivo `.env` nem cópias do banco. A demonstração (`scripts/demo.sh criar`) cria dados que servem para reproduzir a maioria dos casos.

## O que mais interessa

- Ver ou alterar notas, pacotes ou pessoas de um workspace sem ter acesso a ele.
- Entrar sem senha, tomar a conta de alguém ou ganhar um papel maior.
- Abrir um pacote do portal do contador sem o link e o código, ou depois de revogado.
- Ler certificados digitais, senhas ou o `APP_SECRET`.
- Fazer o servidor acessar endereços que não deveria, ou executar código por meio de um arquivo enviado.

## Ao testar

Teste na sua própria instalação. Não teste em servidores de outras pessoas nem nos sistemas da SEFAZ: falhas neles devem ser comunicadas ao próprio órgão.

## O que acontece depois

O relato é analisado, e a resposta vem pelo mesmo canal. Confirmada a falha, a correção é publicada antes dos detalhes, com crédito a quem avisou, se a pessoa quiser. Não há recompensa em dinheiro.

## Versões atendidas

As correções entram somente na versão mais recente da `main`. Mantenha a sua instalação atualizada, como explica o [README](README.md#atualizar).
