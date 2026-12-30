# Arquitetura do NotaX

Status: **aprovada em 26/12/2026** · Etapas 1 a 6 implementadas; no mobile, o iOS ainda não foi compilado · Visão geral e instalação: [README](../../README.md)

## 1. Escopo do MVP

- Somente NFC-e (modelo 65) emitida no **Amazonas** (cUF 13).
- Captura por QR Code, chave de acesso e XML.
- Fechamento mensal, pacote contábil e portal do contador.
- NFS-e e outras UFs entram depois, por pontos de extensão. A NF-e entra só pela busca automática (seção 20).
- A leitura do cupom inteiro por fotografia (OCR) fica para depois do MVP.

## 2. Consulta na SEFAZ-AM

### O que foi verificado em 26/12/2026

| Endereço | Resultado |
|---|---|
| `https://sistemas.sefaz.am.gov.br/nfceweb/formConsulta.do` | Ativo. Pede chave e código de imagem (captcha) |
| `https://www.sefaz.am.gov.br/nfce/consulta` | Ativo. Redireciona para um formulário equivalente |
| `https://sistemas.sefaz.am.gov.br/nfceweb/consultarNFCe.jsp` | Ativo. É o endereço do QR Code. Com os parâmetros do código, ou só com a chave de acesso, mostra a nota inteira e não pede captcha (testado com um cupom real; só com a chave, em 30/12/2026) |
| `https://nfce.sefaz.am.gov.br/` | Falha TLS sem certificado de cliente |

### Consequências

1. **O formulário fica como reserva.** Se a busca direta falhar, o sistema mostra a imagem da SEFAZ, a pessoa digita o código, e o servidor lê a nota na mesma sessão. O captcha não é resolvido nem contornado.
2. **O QR Code ou a chave dão acesso à nota.** A página aberta por eles traz emitente, itens, total e protocolo. Não foi confirmado com a SEFAZ-AM se a consulta automatizada é permitida; por isso ela vem desligada.
3. **O XML é a única origem completa assegurada no MVP.** O download público não existe. A empresa que recebeu a nota pode baixá-la na SEFAZ-AM, no DT-e, com certificado digital; não testado aqui por exigir login. Fora disso, o XML vem do emitente.

O adaptador do AM valida e interpreta o QR Code sem rede. A consulta é uma etapa separada, ligada por quem administra a instalação (`nfce.sefaz_lookup`).

### Regras do adaptador

- Allowlist inicial: `sistemas.sefaz.am.gov.br` e `www.sefaz.am.gov.br`, só HTTPS na porta 443.
- O servidor nunca acessa a URL lida. Ele extrai os parâmetros e monta uma URL própria.
- Na consulta: IPs privados bloqueados após o DNS, nenhum redirecionamento, nenhum cookie, tempo e tamanho limitados.
- QR Code com endereço `http://` pode ser interpretado, mas nunca acessado sem HTTPS.
- Registrar fonte, horário e resultado de cada tentativa.

### Inclusão de outra UF

1. Criar o adaptador e registrá-lo pelo código da UF.
2. Definir allowlist e testes com dados sintéticos.
3. Habilitar a UF em `module_settings`.

Chaves de UF não habilitada recebem HTTP 422 com `UF_NOT_SUPPORTED`. No aplicativo, a captura fica guardada com esse motivo e não é descartada.

## 3. Chave de acesso

| Campo | cUF | AAMM | CNPJ | Modelo | Série | Número | tpEmis | cNF | DV |
|---|---|---|---|---|---|---|---|---|---|
| Tamanho | 2 | 4 | 14 | 2 | 3 | 9 | 1 | 8 | 1 |

- São 44 **caracteres**, não necessariamente dígitos. Com o CNPJ alfanumérico (Nota Técnica Conjunta 2025.001), o formato é `[0-9]{6}[A-Z0-9]{12}[0-9]{26}`.
- DV: módulo 11, pesos de 2 a 9 da direita para a esquerda, com valor do caractere igual a ASCII menos 48. Resto 0 ou 1 resulta em DV 0.
- No MVP, exigir cUF `13` e modelo `65`.
- A chave informa ano e mês, mas não o dia nem o valor. Esses campos ficam vazios até haver uma fonte.

## 4. Visão geral

```text
Vue 3 (web) ──┐
              ├─ HTTPS ─ reverse proxy ─ API Go ─┬─ PostgreSQL (fonte da verdade)
Capacitor ────┘                                  ├─ Dragonfly (cache, rate limit, locks)
                                                 ├─ Storage privado (volume)
                                                 ├─ SMTP (OTP e recuperação de senha)
                                                 └─ SEFAZ-AM (desligado inicialmente)
```

A API é um monólito modular. O mesmo binário executa os trabalhos em segundo plano.

## 5. Decisões técnicas

| Tema | Decisão | Motivo |
|---|---|---|
| HTTP | `net/http` da biblioteca padrão | Evita dependência |
| PostgreSQL | `pgx`, SQL explícito | Transações e tipos sob controle |
| Migrations | `goose`, em `services/api/migrations` | Um único local, embutido no binário |
| ULID | `oklog/ulid/v2` com `crypto/rand` | Biblioteca consolidada |
| Decimais | Tipo próprio `core/decimal`, textual, e `NUMERIC` | Preserva o valor declarado; o sistema só soma e compara, sem precisar de biblioteca |
| Leitura de QR Code | Leitor nativo do navegador; `jsQR` quando não existe | Funciona sem enviar a imagem ao servidor |
| Trabalhos assíncronos | Tabela `jobs` com `FOR UPDATE SKIP LOCKED` | Não perde trabalho se o Dragonfly cair |
| Sessão | Token opaco, com hash no banco | Revogação imediata |
| Sessão web | Cookie `HttpOnly`, `Secure`, `SameSite=Strict` | Token fora do JavaScript |
| Sessão mobile | Token no armazenamento seguro do sistema | Cookies são pouco confiáveis no WebView |
| E-mail | SMTP configurável | Sem fornecedor obrigatório |
| Proxy e arquivos estáticos | Caddy | HTTPS automático com pouca configuração |
| Portas no host | Faixa 283xx, em loopback por padrão | Evita conflito com outros projetos |
| Regras fiscais | Somente em Go | Evita duplicação no frontend |

## 6. Diretórios

```text
apps/web/                 Vue 3
apps/mobile/              Capacitor, reutiliza a aplicação web
packages/contracts/       OpenAPI e tipos TypeScript gerados
packages/ui/              componentes
services/api/
  cmd/server/
  migrations/
  internal/
    core/                 ULID, erros, validação, transação
    authentication/  authorization/  workspace/
    documents/            modelo fiscal comum
    modules/nfce/
      domain/             chave, QR Code
      application/
      infrastructure/uf/am/
      transport/
    modules/nfe/  modules/nfse/     somente contratos
    capture/  accounting/  sharing/  audit/  settings/
    infrastructure/
deployments/docker/
docs/
```

**Diferença em relação à especificação inicial:** `packages/fiscal-core`, `nfce`, `nfe`, `nfse` e `document-reader` não serão criados, pois duplicariam regras que pertencem ao Go. `database/migrations` também não, para manter um só local.

## 7. Contratos entre módulos

```go
// Criado quando houver um segundo módulo fiscal.
type FiscalDocumentModule interface {
	Model() string
	ParseXML(ctx context.Context, r io.Reader) (ParsedDocument, error)
}

// Registrado pelo código da UF ("13" para AM).
type Adapter interface {
	CheckQRCode(q domain.QRCode) error
	LookupPage() string
}

// Implementado somente quando a UF tiver consulta autorizada.
type UFLookup interface {
	Lookup(ctx context.Context, q QRCodeData) (LookupResult, error)
}

type CaptureService interface {
	Capture(ctx context.Context, cmd CaptureCommand) (CaptureResult, error)
}

type DocumentRepository interface {
	FindByAccessKey(ctx context.Context, workspaceID ID, key AccessKey) (Document, error)
	CreateIfAbsent(ctx context.Context, doc Document) (Document, bool, error)
}

type FileStorage interface {
	Put(ctx context.Context, key string, r io.Reader) error
	Open(ctx context.Context, key string) (io.ReadCloser, error)
	Delete(ctx context.Context, key string) error
}

type AccountingPackageService interface {
	Generate(ctx context.Context, workspaceID, periodID ID) (Package, error)
}

type SharingService interface {
	Create(ctx context.Context, cmd CreateShareCommand) (Share, error)
	Revoke(ctx context.Context, workspaceID, shareID ID) error
}
```

## 8. Estados do documento

- **Processamento:** `identified` → `retrieved` → `reviewed`; `failed` permite nova tentativa.
- **Situação fiscal:** `unknown`, `authorized` ou `cancelled`. Começa em `unknown` e só muda com fonte registrada.
- Um XML importado para uma chave já identificada completa o mesmo documento.
- Um XML sem protocolo de autorização é aceito, mas não comprova a situação. A assinatura digital, se não verificada, também deve ser indicada como tal.

## 9. Modelo de dados

IDs usam o domínio `ulid`: texto de 26 caracteres, collation `C`, com `CHECK`. Tabelas de negócio têm `workspace_id`, e as FKs compostas impedem vínculos entre workspaces.

| Domínio | Tabelas |
|---|---|
| Acesso | `users`, `user_sessions`*, `user_tokens`*, `user_avatars`, `workspaces`, `workspace_members`, `workspace_invites`, `workspace_images`, `roles`, `permissions`, `role_permissions` |
| Configuração | `system_settings`, `workspace_settings`, `module_settings` |
| Fiscal | `fiscal_documents`, `fiscal_document_items`, `fiscal_taxes`, `fiscal_payments`, `fiscal_parties`, `fiscal_files`, `fiscal_captures` |
| Contábil | `fiscal_periods`, `accounting_packages`, `accounting_package_documents`* |
| Compartilhamento | `share_links`, `share_otps`, `share_sessions`, `share_access_logs` |
| Operação | `audit_logs`, `idempotency_records`, `security_events`, `jobs`* |

\* Não consta na especificação e é necessária para requisitos já descritos nela.

Regras principais:

- Índice único em `(workspace_id, access_key)` quando a chave existir.
- `fiscal_taxes` tem uma linha por tributo (ICMS, PIS, COFINS, IBS, CBS, IS e outros), com base, alíquota e valor. Acomoda a reforma tributária sem calcular nada.
- Emissão em `TIMESTAMPTZ`, mais a data local escrita no XML. A competência usa a data local, pois o Amazonas tem dois fusos.
- Sem XML, a competência vem do AAMM da chave.
- Um período fechado não muda. Correções exigem reabertura e geram nova versão do pacote.

## 10. Migrations

1. Domínio `ulid`, usuários, sessões, workspaces e RBAC
2. Configurações, auditoria, segurança, idempotência e `jobs`
3. Documentos, partes, itens, tributos, pagamentos, arquivos e capturas
4. Competências e pacotes contábeis
5. Compartilhamento

## 11. Endpoints a acrescentar

A especificação exige estas funções, mas não lista suas rotas:

- `POST /auth/password-reset` e `POST /auth/password-reset/confirm`
- `POST /auth/email-verification` e `POST /auth/email-verification/confirm`
- `GET /auth/sessions` e `DELETE /auth/sessions/{id}`
- `GET`, `POST` e `PATCH` em `/workspaces`
- `GET`, `POST`, `PATCH` e `DELETE` em `/workspaces/{id}/members`
- `POST /fiscal-periods/{id}/reopen`

## 12. Decisões da Etapa 1

- **Confirmação de e-mail:** não constava na especificação. Só contas confirmadas podem ser adicionadas a um workspace; sem isso, alguém poderia cadastrar o e-mail de outra pessoa e receber o acesso dela.
- **Links por e-mail:** o segredo vai no fragmento da URL, que não chega ao servidor. É gerado no momento do envio, nunca fica na fila, e o banco guarda só o hash.
- **Sessão:** validada no PostgreSQL a cada requisição. Expira após 7 dias sem uso ou 30 dias no total, valores ajustáveis em `system_settings`.
- **CSRF:** `SameSite=Strict` e verificação de origem. Requisições com `Authorization` não usam cookie. A exceção para o aplicativo está na seção 17.
- **Rate limit sem Dragonfly:** cada instância passa a contar em memória. O limite nunca deixa de existir.
- **Papéis:** `owner` faz tudo no workspace e é o único que define quem acessa. `admin` cuida das notas, dos fechamentos e das entregas. `member` captura e revisa. `viewer` só consulta e baixa. Uma pessoa pode participar de vários workspaces, com um papel em cada. Todo workspace mantém ao menos um proprietário.
- **Cadastro revela se o e-mail já existe:** aceito em troca de uma mensagem clara, com limite por IP. Login e recuperação de senha não revelam.
- **Idempotência:** a tabela existe, mas o cabeçalho `Idempotency-Key` só será tratado com as capturas, na etapa 2.
- **Limites de tentativas:** estão no código. Torná-los configuráveis fica para a implementação dos endpoints de configurações.

## 13. Decisões da Etapa 2

- **Escopo da requisição:** as rotas de NFC-e exigem o cabeçalho `X-Workspace-Id`. A participação e a permissão são verificadas no PostgreSQL a cada chamada.
- **QR Code:** aceita as versões 2 e 3, on-line e em contingência. O hash do CSC e a assinatura não são verificados. Só as notas em contingência trazem dia e valor. A captura não consulta a SEFAZ; ver a seção 18.
- **Precedência das fontes:** chave < QR Code < XML. Uma captura só acrescenta dados; nunca apaga os de uma fonte melhor.
- **XML recusado:** com DTD, de homologação, de outro modelo ou com dados que contradizem a chave ou o protocolo.
- **Divergência de totais:** gera aviso, sem impedir a importação.
- **Assinatura do XML:** conferida na importação: assinatura RSA-SHA1 do leiaute, resumo do `infNFe` na forma canônica, certificado da ICP-Brasil válido na data da emissão e com a mesma raiz de CNPJ do emitente. O resultado fica em `signature_verified`. Um arquivo sem ela é aceito, mas aparece como não conferido. O protocolo da SEFAZ dentro do arquivo não é assinado, então a autorização continua "segundo o arquivo".
- **XML e SEFAZ:** um arquivo só substitui os dados da SEFAZ com a assinatura conferida (`XML_NOT_SIGNED`) e o mesmo valor, data e protocolo (`XML_SEFAZ_MISMATCH`). Na ordem inversa, a página da SEFAZ substitui o arquivo sem assinatura ou divergente. Um arquivo assinado substitui outro que não é.
- **Limites do XML:** até 150 mil elementos e 990 itens, conferidos antes de montar as estruturas, e textos com folga sobre o leiaute. Só quatro arquivos são lidos ao mesmo tempo.
- **Espaço em disco:** `storage.account_gb` limita a soma dos XML e pacotes criados por uma conta, em todos os workspaces. Quem administra a instalação não tem limite.
- **Limites de uso:** os que dependem do tamanho da instalação ficam em `limits.*`, na aba **Instalação → Limites**, e valem em até cinco segundos. Os que protegem códigos e links são fixos. A listagem de notas também tem teto de buscas simultâneas e de tempo.
- **Situação fiscal:** `authorized` significa "segundo a página da SEFAZ" ou "segundo o protocolo contido no XML"; a interface, o PDF e o CSV dizem qual e se a assinatura do arquivo foi conferida.
- **Tributos:** gravados como declarados, com o grupo original em `details`. Grupos desconhecidos são preservados, o que acomoda novos leiautes.
- **Idempotência:** o registro fica na mesma transação da captura; uma tentativa recusada não consome a chave. No lote, o `id` de cada item faz esse papel. No XML, a chave de acesso e o hash do arquivo.
- **Arquivos:** gravados antes do COMMIT. Uma falha nesse ponto pode deixar um arquivo sem registro, nunca um registro sem arquivo.
- **Lote de XML:** vários arquivos por envio. ZIP não é aceito.

## 14. Decisões da Etapa 3

- **Dados manuais:** a pessoa só preenche data, valor e emitente quando a nota não os informou. O campo fica em `manual_fields`, e dados de fonte fiscal nunca são editáveis. O XML substitui os manuais, e a troca fica no histórico.
- **Revisão:** marca que alguém conferiu a nota; não altera a situação fiscal. Alterar dados ou receber uma fonte melhor desfaz a revisão.
- **Edição simultânea:** toda alteração exige a `version` lida. Se outra pessoa salvou antes, a API responde 409.
- **Histórico e auditoria:** guardam o valor anterior e o novo. O conteúdo das observações não é copiado. O histórico da nota é visível a todos os membros; a auditoria do workspace, com IP, só a proprietários e administradores.
- **Apagar nota:** quem pode revisar também pode apagar, com o mês aberto. A exclusão vale só no NotaX, fica na auditoria e não altera pacotes já entregues: eles guardam a própria cópia, e o XML usado por um pacote é mantido.
- **Arquivos:** o SHA-256 é conferido a cada download, que fica registrado. Não há URL pública nem temporária.
- **Busca:** ignora acentos (extensão `unaccent`) e percorre as notas do workspace sem índice de texto. Se o volume crescer, avaliar `pg_trgm`.

## 15. Decisões da etapa contábil

- **Competência:** é criada junto com a primeira nota do mês. O mês vem da chave de acesso.
- **Fechamento e pacote:** são uma só operação. O pedido confere o mês e o põe em `closing`; o pacote é gerado em segundo plano, e o mês só passa a `closed` na transação que grava o pacote. Por isso `POST /accounting/packages`, previsto na especificação, não existe.
- **Conferência:** a API devolve uma `revision` com o resumo. Se alguma nota mudar antes do pedido, a resposta é 409. Se mudar entre o pedido e o início da geração, o mês volta a aberto, com o motivo em `closingError`. Pendências exigem confirmação explícita.
- **Mês fechado:** a edição manual exige reabertura. Capturas continuam aceitas, para nenhuma nota se perder; o pacote entregue não muda, e o mês sinaliza quantas notas chegaram ou mudaram depois.
- **Imutabilidade:** o banco recusa alterações em pacotes. Cada novo fechamento cria outra versão, e o SHA-256 é conferido a cada download.
- **Conteúdo:** uma pasta com o nome do workspace, contendo `00_Resumo_AAAA-MM.pdf`, `01_Notas_Fiscais` (um PDF por nota, com data, número, loja e valor no nome; a subpasta `Layout_SEFAZ` traz as mesmas NFC-e no formato da consulta da SEFAZ), `02_Planilhas` (CSV de documentos, compras, itens, tributos, pendências e histórico) e `manifest.json` com o hash de cada arquivo. As observações das notas vão para `documentos.csv`.
- **Nomes:** o ZIP se chama `workspace_AAAA-MM_data_hora.zip`, no horário de Manaus. Os nomes não têm acentos nem símbolos recusados pelo Windows. Pacotes anteriores ao formato 2 mantêm o conteúdo antigo.
- **PDF da nota:** cópia para leitura, só com o que a fonte informou. Não imita o DANFE e diz isso no rodapé.
- **CSV:** ponto e vírgula, vírgula decimal e UTF-8 com BOM. Textos que uma planilha leria como fórmula recebem um apóstrofo.
- **Tributos:** são somas do que as notas declaram, sempre com o aviso de que não são créditos.
- **Papéis:** todos consultam e baixam; só proprietários e administradores fecham e reabrem.
- **Sem limite de notas:** o mês é lido em blocos de 200 por um cursor, sempre do mesmo instante do banco. Os PDF são desenhados em paralelo, com até metade dos núcleos, e gravados na ordem de emissão. O ZIP vai direto para o storage, e as planilhas e a lista do manifesto passam por arquivos temporários. A memória quase não cresce com o mês. Em uma máquina de desenvolvimento de 12 núcleos, 100 mil notas de um item levaram 2min26s, com 218 MB de memória no pico. O PDF do resumo lista as primeiras 5.000 notas e aponta para `documentos.csv`, que traz todas.
- **Fila dos fechamentos:** é própria, com dois executores por instância. A reserva é renovada durante a geração. Ao encerrar o processo, o trabalho volta à fila na hora; em uma queda, em até dois minutos. Ele recomeça do zero, no máximo cinco vezes. Uma falha reabre o mês e apaga o que foi gravado. `reopen` durante a geração a cancela.

## 16. Decisões da etapa de compartilhamento

- **Primeira conta:** `/setup` só funciona enquanto não existe nenhuma conta, e o cadastro comum espera por ela. A conta recebe o papel `develop`. O código exigido é derivado do `APP_SECRET`: não fica no banco nem nos registros, e `server setup-code` o mostra a quem opera o servidor.
- **Superadministrador:** alcança o mesmo que a develop, e pode haver vários. Só a develop concede, retira, altera ou suspende um. Um superadministrador não muda a conta de outro nem a da develop.
- **Conta `develop`:** é a autoridade máxima da instalação. Age como proprietária de todos os workspaces, inclusive para ver as notas, e administra contas e configurações globais em `/develop`. É única e não pode ser suspensa. As mudanças que faz ficam na auditoria com o nome dela; consultas não são registradas. As regras de integridade valem também para ela: pacotes são imutáveis e dados de fonte fiscal não são editáveis.
- **Suspensão de contas:** encerra as sessões na hora e impede a entrada, sem apagar dados.
- **O que o contador vê:** cada nota é copiada no fechamento (`snapshot`). O portal mostra essa cópia, e não a nota atual, que pode ter mudado.
- **Dois canais:** quem compartilha copia o link e o envia como preferir; o NotaX só envia o código, ao e-mail informado. A mensagem não traz texto escrito por usuários, para não servir a golpes. Compartilhar exige e-mail confirmado.
- **Segredo do link:** 256 bits no fragmento da URL, mostrado uma vez. O banco guarda só o hash.
- **Código:** gerado no envio, nunca na fila, e guardado como HMAC com `APP_SECRET`. Só o último vale. Além das 5 tentativas por código, 30 erros sem nenhum acerto bloqueiam o link.
- **Sessão do contador:** cookie próprio, trocado após o código e sem relação com contas. Link, revogação e validade são conferidos no PostgreSQL a cada requisição.
- **Limite de acessos:** conta cada entrada com código. Reabrir o link com a sessão ativa não conta, e quem já entrou continua até a sessão acabar.
- **Rotas acrescentadas:** `POST /public/share-otp` (pedir o código), `GET /shares/{id}/accesses`, e notas e downloads sob `/public/accounting-package`.
- **Parâmetros:** validade, tentativas, intervalos e limites ficam em `system_settings`, com prefixo `share.`. Os registros de acesso são mantidos por 365 dias.
- **Limitação:** quem baixou os arquivos continua com eles após a revogação.

## 17. Decisões da etapa mobile

- **Mesmas telas:** `apps/mobile` compila a aplicação web e fornece só o que depende do aparelho, pela interface `Platform` (`apps/web/src/lib/platform.ts`). O web não carrega código do Capacitor.
- **Servidor configurável:** cada instalação tem o próprio endereço, sempre com HTTPS. Trocar de servidor encerra a sessão no aparelho.
- **Origem:** as telas usam `app.notax.localhost`, domínio reservado. A API aceita essa origem somente com o token em `Authorization` e ignora qualquer cookie que venha dela.
- **Sessão:** token guardado no Keystore (Android) ou no Keychain (iOS). Sair sem conexão apaga a sessão do aparelho; no servidor, ela termina ao expirar ou quando for encerrada em Configurações.
- **Fila de capturas:** toda captura é gravada no SQLite antes do envio e só sai após a confirmação do servidor. O ULID gerado no aparelho é a chave de idempotência. Falhas temporárias são repetidas em intervalos de 5 segundos a 5 minutos; recusas ficam visíveis até a pessoa tentar de novo ou descartar.
- **Dono da captura:** cada item pertence a um servidor, uma conta e um workspace, e só é enviado por eles.
- **Sem conexão:** o aplicativo abre com os últimos dados da conta e captura normalmente. Consultar notas e fechamentos exige conexão.
- **Envio com o aplicativo fechado:** não existe. A fila anda enquanto o aplicativo está aberto.
- **Dados no aparelho:** a fila e os dados da conta ficam na área privada do aplicativo, sem criptografia própria, e fora dos backups no Android.
- **Downloads:** o arquivo vai para uma pasta temporária e é entregue ao menu de compartilhamento do sistema. O próximo download apaga o anterior.
- **Fotografar o cupom inteiro:** depende de OCR e continua fora do MVP. A galeria serve para ler o QR Code de uma foto.

## 18. Decisões da consulta à SEFAZ-AM

- **Separada da captura:** a nota é salva na hora, e a busca entra na fila na mesma transação. Uma fila própria evita que a lentidão da SEFAZ atrase os e-mails. São até 8 tentativas em cerca de 20 minutos; depois, a pessoa pode repetir.
- **Automática com QR Code ou chave:** a chave abre a mesma página. Como ela pode ter sido digitada errada, uma nota que a SEFAZ não mostra falha em 3 tentativas, cerca de 30 segundos. O conteúdo de um QR Code já lido não é trocado pela chave. Se a busca falhar, resta o formulário, com o código da imagem digitado pela pessoa. A sessão vale cinco minutos e um envio, e fica na memória da API. A nota passa pelas mesmas conferências da página do QR Code.
- **Uma consulta por nota:** ler de novo o QR Code de uma nota completa não gera outra.
- **Sem XML na interface:** a contabilidade não o usa. As telas não o pedem nem o mostram, e o ZIP não o traz. Uma nota conta como completa quando tem os dados, venham da SEFAZ ou de um arquivo. A API ainda importa XML, e a busca de NF-e depende dele.
- **Lote de fotos:** lidas no aparelho, uma por vez. Uma falha não interrompe as demais, e o limite de capturas por minuto só faz o lote esperar.
- **Precedência:** chave < QR Code < página da SEFAZ < XML. O XML substitui todos os dados da página.
- **Conferência:** chave, CNPJ, número, série, mês e ambiente precisam bater, e a quantidade de itens lidos precisa ser a declarada. Se algo falhar, nada é gravado.
- **Formato do ZIP:** ao baixar, a pessoa escolhe os PDF do NotaX, os da SEFAZ ou ambos (`?format=`). O pacote guardado é sempre o completo; a cópia parcial é feita na hora, com o `manifest.json` refeito. O link do contador entrega o completo.
- **Opções do PDF:** cada workspace escolhe o texto do rodapé (padrão, próprio ou nenhum) e a identificação deitada na margem direita de cada folha, com os dados que quiser; a esquerda fica livre para furar e arquivar. As duas vêm ligadas, valem para os dois layouts e ficam em `workspace_settings` (chave `pdf`). Pacotes já gerados não mudam.
- **O que fica só no PDF:** consumidor, horários (vêm sem fuso), forma de pagamento (nem sempre informada) e endereço da loja. São guardados como texto em `fiscal_documents.receipt`, sem virar dados, e a API não os devolve. O PDF da nota, na tela e no pacote, mostra o mesmo conteúdo da página da SEFAZ; o consumidor aparece nele quando foi identificado.
- **Avisos e cancelamento:** ainda não vimos uma página assim. Qualquer aviso deixa a situação fiscal em aberto e orienta a conferir no site.
- **QR Code cortado:** quando o leitor comum falha, os marcadores de canto são reconstruídos (`repairQr.ts`). Funciona com até 2 colunas perdidas e depende da correção de erros do próprio código. Vale para fotos e para a câmera do navegador; o leitor nativo do aplicativo não passa por ele.
- **Formatos de foto:** o navegador abre JPG, PNG, WebP e AVIF. HEIC, padrão do iPhone, usa `libheif-js` (LGPL-3.0) quando o navegador não o conhece; por isso a política de segurança permite WebAssembly (`wasm-unsafe-eval`), mas não `eval`.

## 19. Decisões de perfil e usuários

- **Foto:** o navegador recorta e reduz; o servidor regrava em JPEG, sem os metadados originais, como a localização. Fica no PostgreSQL, só visível para a própria pessoa.
- **Tela de entrada:** a conta develop liga ou desliga "Criar conta" e "Esqueci a senha" em Instalação. A API recusa o que estiver desligado; `GET /setup` informa a tela. Convites e links de acesso enviados pela conta develop continuam valendo.
- **Identidade visual:** laranja, branco e preto. No símbolo e no nome, "Nota" acompanha o texto (preta no claro, branca no escuro) e o X é laranja, sempre sem fundo atrás. No menu laranja, o X do nome clareia para continuar visível. As cores ficam em `apps/web/src/main.css`; textos usam um laranja próprio, por contraste.
- **Gravatar:** opcional, só quando a pessoa pede no perfil. O servidor envia o hash SHA-256 do e-mail, copia a foto e a guarda como qualquer outra. O navegador nunca fala com o Gravatar.
- **Logotipo do workspace:** mesmo tratamento da foto, mas sem corte e com a transparência do PNG mantida. Todos os membros veem; proprietários e administradores trocam.
- **Senha:** a troca exige a senha atual, mantém a sessão em uso, encerra as outras e cancela links pendentes. A pessoa recebe um aviso por e-mail.
- **E-mail:** só muda depois que o link enviado ao novo endereço é aberto. O endereço antigo é avisado.
- **Cadastro pela develop:** com senha definida, a conta já nasce com o e-mail aceito, e a develop responde por ele. Sem senha, a pessoa cria a dela por um link.
- **Convite:** o proprietário convida quem ainda não tem conta, mesmo com o cadastro público desligado. O link só existe no e-mail, e deixa de valer se for cancelado, expirar ou se quem convidou perder a permissão.
- **Conta aberta com o e-mail de outra pessoa:** se nunca foi confirmada, passa a quem abre o convite; a senha é trocada e as sessões anteriores são encerradas.
- **Áreas separadas:** o menu tem quatro grupos. Notas e Contabilidade são do workspace em uso, com o nome dele no topo. Gestão (Workspaces e Usuários) e Sistema (Instalação) não dependem dele. Cada página tem abas, e a Instalação tem também subabas; as duas ficam no endereço.
- **Gestão de um workspace sem trocar o que está em uso:** a página dele lê e altera os próprios dados; só "Usar este workspace", ou abrir as notas dele, muda a escolha.
- **Conta de outra pessoa:** a develop corrige nome e e-mail, define a senha e os acessos. Tudo fica na auditoria, o endereço antigo é avisado, e a própria conta develop só muda no perfil.
- **Servidor de e-mail na tela:** só a develop configura o SMTP em Instalação → E-mail, porque por ele passam os links que trocam a senha de qualquer conta. Sem configuração salva, valem as variáveis `SMTP_*`. A senha é cifrada com chave derivada do `APP_SECRET`, nunca volta pela API e precisa ser informada de novo quando servidor, porta ou usuário mudam, para não ser enviada a outro endereço.
- **Testes de e-mail:** conexão e envio usam o que está na tela, mesmo sem salvar, com limite de 20 a cada 10 minutos.
- **Modelos de e-mail:** só assunto e texto são editáveis, com variáveis por modelo; o HTML é sempre do sistema. O modelo que leva um link ou código não pode ser salvo sem ele, nem com o link colado a outro endereço.
- **Nomes no convite:** o nome da pessoa ou do workspace que contém endereço, e-mail ou telefone é omitido do e-mail, para que o convite não sirva a golpes.
- **Limites de login:** por rede (em IPv6, o /64), por rede e conta, e por conta. O último não barra uma rede de onde a conta já entrou, para que erros propositais não deixem a pessoa de fora.
- **Demonstração:** `/server demo` cria e apaga dados fictícios marcados, sem consultar a SEFAZ. Exige que a conta inicial já exista. A mesma operação fica em Instalação → Demo, só para a develop (nem para superadministradores), com registro na auditoria. Uma trava no banco impede que a tela e o terminal a executem ao mesmo tempo.

## 20. Decisões da busca automática de NF-e

- **O que cobre:** NF-e (modelo 55) emitidas contra o CNPJ do certificado, pelo serviço nacional `NFeDistribuicaoDFe`. NFC-e (modelo 65) não é distribuída por ele, e não foi encontrado serviço equivalente.
- **Certificado A1:** um por workspace, e cada CNPJ em um só workspace, porque a SEFAZ limita as consultas por empresa. A chave e a cadeia ficam cifradas com AES-256-GCM, com chave derivada do `APP_SECRET` e presa ao workspace. A senha não é guardada, e nenhuma operação devolve o certificado. Trocar o `APP_SECRET` obriga a cadastrar os certificados de novo.
- **Emissor:** só entram certificados da ICP-Brasil, para que ninguém reserve o CNPJ de outra empresa com um certificado feito em casa. As autoridades ficam em `services/api/internal/core/icpbrasil/icp-brasil.pem`, da lista publicada pelo ITI, e precisam ser atualizadas quando surgir uma raiz nova.
- **Leitura do arquivo:** ocorre em outro processo, encerrado após 5 segundos. O próprio `.pfx` define quantas vezes a senha é processada, e um arquivo adulterado prenderia um núcleo por tempo indeterminado.
- **Ligada por workspace:** vem desligada, e só proprietários e administradores a configuram. `nfe.distribution` desliga a busca em toda a instalação.
- **Limites da SEFAZ:** sem novidades (137, ou `ultNSU` igual a `maxNSU`) ou com consumo indevido (656), espera uma hora, inclusive para "Buscar agora". O NSU só avança depois de o lote ser gravado; repetir um lote não duplica notas.
- **Filtro:** só entram notas em que a empresa é a destinatária. O mesmo serviço entrega notas em que ela é transportadora ou autorizada.
- **Ciência da Operação (210210):** sem ela, a SEFAZ costuma entregar só o resumo, que aparece em "Notas só com o resumo" e não vira nota. O envio é opcional e vem desligado, por ser uma declaração fiscal em nome da empresa. Não há confirmação, desconhecimento nem recusa da operação.
- **Cancelamento:** o evento 110111 marca a nota como cancelada. Ela continua na lista e no pacote, como pendência, mas sai dos totais.
- **Conexão:** TLS 1.2 com renegociação, exigida pelo servidor. O serviço de eventos usa a raiz ISRG Root YR, incluída no projeto por faltar nas listas comuns; a verificação nunca é desligada.
- **Não testado:** a troca real com a SEFAZ, que exige um certificado válido. Os testes usam certificado e respostas fictícios, e a assinatura foi conferida com `xmlsec1`.

## 21. Riscos

| Risco | Impacto | Tratamento |
|---|---|---|
| Nota capturada sem itens | Alto: reduz o valor do QR Code | Mostrar como pendência, aceitar XML e testar o QR Code do AM |
| Consulta automática não permitida ou instável | Alto | Manter captura independente da consulta |
| Mudança no endereço ou no leiaute do QR Code | Médio | Isolar no adaptador e na allowlist |
| Dados pessoais nas notas | Alto | Storage privado, logs sem conteúdo e retenção definida |
| E-mail indisponível impede o acesso do contador | Médio | Nova tentativa e download ZIP pelo usuário |

## 22. Ordem de implementação

1. **Fundação:** repositório, Docker, migrations 1 e 2, autenticação e workspaces
2. **Captura AM:** chave, QR Code, XML, idempotência e migration 3
3. **Documentos:** visualização, revisão, histórico e auditoria
4. **Contábil:** competências, fechamento e pacote
5. **Compartilhamento:** portal, OTP e revogação
6. **Mobile:** câmera, scanner e fila offline
7. **Publicação:** revisão de segurança, documentação e licença

## 23. Pendências

- [ ] Compilar e testar o aplicativo no iOS, com um Mac.
- [ ] Testar o leitor e a lanterna em aparelhos reais.
- [ ] Testar o QR Code de uma NFC-e real do AM, sem incluí-la no repositório.
- [ ] Conferir a busca automática com um certificado real.
- [ ] Confirmar com a SEFAZ-AM as condições de consulta automatizada, antes de abrir uma instalação ao público.
- [ ] Conferir a página da SEFAZ-AM com notas que tenham desconto, cancelamento ou contingência.
- [x] Conferir os formatos do QR Code v2 e v3 na NT 2025.001 v1.02.
- [ ] Conferir se há versão mais recente da NT 2025.001 e ler o texto oficial da NT Conjunta 2025.001 (CNPJ alfanumérico), cuja regra veio de fontes secundárias.
- [ ] Testar a importação com um XML real do AM e conferir o leiaute vigente de IBS, CBS e IS.

## Fontes

- [Serviços da NF-e, Portal Nacional](https://www.nfe.fazenda.gov.br/portal/webServices.aspx)
- [Download de arquivos XML, SEFAZ-AM](https://www.sefaz.am.gov.br/portfolio-servicos/detalhes/2503)
- [Certificados raiz da Let's Encrypt](https://letsencrypt.org/certificates/)
- [Formulário de consulta da SEFAZ-AM](https://sistemas.sefaz.am.gov.br/nfceweb/formConsulta.do)
- [Fórum ACBr: endereços da NFC-e do Amazonas](https://www.projetoacbr.com.br/forum/topic/40618-nfc-e-40-amazonas/)
- [Decreto AM 34.459/2014](https://www.legisweb.com.br/legislacao/?id=265724)
- [Tecnospeed: NT Conjunta 2025.001](https://blog.tecnospeed.com.br/novo-cnpj-nota-tecnica/)
- [Receita Federal: CNPJ alfanumérico](https://www.gov.br/receitafederal/pt-br/centrais-de-conteudo/publicacoes/perguntas-e-respostas/cnpj/cnpj-alfanumerico.pdf)
- [NT 2025.001 v1.02: QR Code v3](https://inventti.com.br/wp-content/uploads/2025/09/NT2025.001_v1.02-NFCe_qrCode_v3.pdf) (formatos do QR Code)
