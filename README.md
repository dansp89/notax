# NotaX

**Suas notas. Sua organização. Seu controle.**

Plataforma open-source para capturar NFC-e, organizá-las por competência e entregá-las à contabilidade. O NotaX organiza evidências fiscais; não apura tributos nem calcula créditos.

> Em desenvolvimento. Já funcionam contas, workspaces e a captura de NFC-e do Amazonas por QR Code, chave de acesso e XML, com busca, revisão, histórico, auditoria e fechamento mensal com pacote para baixar. O envio direto à contabilidade e o aplicativo vêm nas próximas etapas.
>
> O QR Code e a chave identificam a nota, mas não trazem os itens. Para ter a nota completa, importe o XML.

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

O navegador alerta sobre o certificado local, que é autoassinado. As migrations são aplicadas quando a API inicia.

## Desenvolver

Requisito adicional: [Bun](https://bun.sh). O Go roda em contêiner.

```bash
bun install
bun run dev            # interface em http://localhost:28373, usando a API do Docker
bun run check          # contrato, tipos e testes do frontend
scripts/test-api.sh    # testes da API com PostgreSQL e Dragonfly descartáveis
bun run contracts      # gera os tipos após alterar packages/contracts/openapi.yaml
```

## Estrutura

| Diretório | Conteúdo |
|---|---|
| `services/api` | API em Go e migrations |
| `apps/web` | Interface em Vue 3 |
| `packages/contracts` | Contrato OpenAPI e tipos gerados |
| `packages/ui` | Componentes reutilizáveis |
| `deployments/docker` | Compose, imagens e proxy |

Leia também a [arquitetura](docs/architecture/arquitetura.md).

## Produção

Ainda não recomendado: backup, restauração e revisão de segurança fazem parte das próximas etapas.

## Licença

[MIT](LICENSE)
