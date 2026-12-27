# NotaX

**Suas notas. Sua organização. Seu controle.**

Plataforma open-source para capturar NFC-e, organizá-las por competência e entregá-las à contabilidade. O NotaX organiza evidências fiscais; não apura tributos nem calcula créditos.

> Em desenvolvimento. Já funcionam contas, workspaces e a captura de NFC-e do Amazonas por QR Code e chave de acesso, com busca, revisão, histórico, auditoria, fechamento mensal com pacote para baixar e portal temporário para o contador. O aplicativo Android captura notas mesmo sem conexão; o projeto iOS existe, mas ainda não foi compilado nem testado.
>
> Pelo QR Code, os itens e valores vêm da SEFAZ automaticamente. Pela chave digitada, a SEFAZ pede o código de uma imagem. Várias fotos podem ser enviadas de uma vez.

## Executar localmente

Requisito: Docker com Compose.

```bash
scripts/setup-env.sh   # cria deployments/docker/.env com senhas aleatórias
cd deployments/docker
docker compose -f docker-compose.yml -f docker-compose.dev.yml up -d --build --wait
```

| Endereço | Conteúdo |
|---|---|
| https://localhost:28343 | Aplicação |
| https://localhost:28343/docs/ | Documentação da API |
| http://localhost:28325 | E-mails enviados no ambiente de desenvolvimento |

No primeiro acesso, a página `/setup` cria a conta inicial, com o papel `develop`. Quem chegar primeiro a cria: conclua esse passo antes de expor a instalação na internet.

O navegador alerta sobre o certificado local, que é autoassinado. As migrations são aplicadas quando a API inicia.

Ao atualizar uma instalação anterior, acrescente `APP_SECRET` ao `deployments/docker/.env`, com pelo menos 32 caracteres aleatórios. Instalações novas já o recebem do script.

Guarde uma cópia do `APP_SECRET`: ele também cifra os certificados digitais da busca automática de NF-e e a senha do servidor de e-mail, que não abrem sem ele.

O servidor de e-mail e os textos das mensagens são configurados em **Instalação → E-mail**, com testes de conexão e de envio. As variáveis `SMTP_*` valem enquanto nada for salvo ali. O cadastro público fica em **Instalação → Acesso**.

## Demonstração

```bash
scripts/demo.sh criar      # cria contas, workspaces, notas, meses e links fictícios
scripts/demo.sh ver        # mostra se existe e o que contém
scripts/demo.sh recriar    # apaga e cria de novo, com as datas de hoje
scripts/demo.sh apagar     # apaga tudo do demo, e só dele
```

A conta develop também cria, recria e apaga a demonstração em **Instalação → Demo**. Os superadministradores não têm essa opção.

`criar` mostra as contas e uma senha sorteada; `--senha` define outra. As contas usam o domínio reservado `demo.notax.example`, nenhuma administra a instalação, e nada é enviado à SEFAZ nem por e-mail. O certificado digital fica de fora, porque um fictício não funciona.

`apagar` para se uma conta real tiver incluído notas em um workspace do demo; `--forcar` as apaga também. Dados de workspaces reais nunca são apagados.

## Desenvolver

Requisito adicional: [Bun](https://bun.sh). O Go roda em contêiner.

```bash
bun install
bun run dev            # interface em http://localhost:28373, usando a API do Docker
bun run check          # contrato, tipos e testes do frontend
scripts/test-api.sh    # testes da API com PostgreSQL e Dragonfly descartáveis
bun run contracts      # gera os tipos após alterar packages/contracts/openapi.yaml
```

## Aplicativo

```bash
scripts/build-android.sh            # APK de desenvolvimento
scripts/build-android.sh release    # AAB para a loja
```

O resultado fica em `apps/mobile/android/app/build/outputs`. Na primeira abertura, o aplicativo pede o endereço do servidor, que precisa usar HTTPS com certificado válido. `NOTAX_SERVER=https://…` já deixa um endereço definido.

Para assinar a versão da loja, defina `NOTAX_KEYSTORE`, `NOTAX_KEYSTORE_PASSWORD`, `NOTAX_KEY_ALIAS` e `NOTAX_KEY_PASSWORD`. Nunca coloque a chave no repositório.

Para testar com o ambiente local em um aparelho ligado por USB:

1. Extraia o certificado: `docker compose cp proxy:/data/caddy/pki/authorities/local/root.crt notax-ca.crt`
2. Copie-o para o aparelho e instale-o como certificado de CA nas configurações de segurança. Só a versão de desenvolvimento o aceita.
3. Execute `adb reverse tcp:28343 tcp:28343` e use o endereço `https://localhost:28343`.

O iOS exige um Mac com Xcode: `bun run --cwd apps/mobile sync` e depois abra `apps/mobile/ios/App/App.xcodeproj`.

## Estrutura

| Diretório | Conteúdo |
|---|---|
| `services/api` | API em Go e migrations |
| `apps/web` | Interface em Vue 3 |
| `apps/mobile` | Aplicativo Capacitor, com as mesmas telas |
| `packages/contracts` | Contrato OpenAPI e tipos gerados |
| `packages/ui` | Componentes reutilizáveis |
| `deployments/docker` | Compose, imagens e proxy |

Leia também a [arquitetura](docs/architecture/arquitetura.md).

## Produção

Ainda não recomendado: backup, restauração e revisão de segurança fazem parte das próximas etapas.

## Licença

[MIT](LICENSE)

A leitura de fotos HEIC usa a biblioteca [libheif-js](https://github.com/catdad-experiments/libheif-js), sob a LGPL-3.0. Ela é distribuída sem alterações, em um arquivo separado, carregado só quando uma foto precisa dele.
