# NotaX

**Suas notas. Sua organização. Seu controle.**

O NotaX lê os cupons fiscais de compra (NFC-e), busca os dados na SEFAZ, organiza tudo por mês e gera um pacote pronto para a contabilidade. É uma plataforma brasileira, de código aberto, que você instala no seu próprio servidor.

> **Situação do projeto:** em desenvolvimento. Atende por enquanto **somente NFC-e emitidas no Amazonas**. É de outro estado? [Envie um cupom de exemplo](#ajude-a-incluir-o-seu-estado). O NotaX organiza documentos: não apura tributos, não calcula créditos e não substitui o documento fiscal.

## Sumário

- [Tecnologias](#tecnologias)
- [O que ele faz](#o-que-ele-faz)
- [Telas](#telas)
- [Instalação](#instalação)
- [Primeiros passos](#primeiros-passos)
- [Como usar](#como-usar)
- [Papéis e permissões](#papéis-e-permissões)
- [Configuração](#configuração)
- [Demonstração](#demonstração)
- [Backup e restauração](#backup-e-restauração)
- [Produção](#produção)
- [Coolify](#coolify)
- [Aplicativo móvel](#aplicativo-móvel)
- [Desenvolvimento](#desenvolvimento)
- [Problemas comuns](#problemas-comuns)
- [Segurança e privacidade](#segurança-e-privacidade)
- [Limitações](#limitações)
- [Ajude a incluir o seu estado](#ajude-a-incluir-o-seu-estado)
- [Contribuir](#contribuir)
- [Licença](#licença)

## Tecnologias

| Camada | Tecnologias |
|---|---|
| **API** | Go 1.26, em um monólito modular |
| **Interface** | Vue 3, TypeScript, Vite e Tailwind CSS 4 |
| **Aplicativo** | Capacitor 9, com as mesmas telas da web, e SQLite para as capturas sem conexão |
| **Dados** | PostgreSQL 18, com Dragonfly para limites de uso |
| **Contrato da API** | OpenAPI, com documentação interativa em Scalar |
| **Entrega** | Docker Compose e Caddy, com HTTPS automático |
| **Ferramentas** | Bun, para pacotes, compilação e testes da interface |

## O que ele faz

- **Captura** por câmera, fotos do QR Code (várias de uma vez) ou chave de acesso, digitada ou lida de uma foto.
- **Dados da SEFAZ-AM:** loja, itens, valores, pagamento e protocolo de autorização.
- **Organização** por mês, com busca, filtros, revisão, observações e histórico de cada nota.
- **PDF de cada nota** em dois layouts, NotaX e SEFAZ, com rodapé e identificação lateral opcionais. No celular, com pinça para ampliar, giro e tela cheia, e botão para imprimir.
- **Fechamento do mês** em um ZIP com os PDFs, o resumo e planilhas CSV.
- **Portal do contador:** link temporário, protegido por um código enviado por e-mail.
- **Vários workspaces**, cada um com suas pessoas, papéis e logotipo.
- **Busca automática de NF-e** (modelo 55) com certificado digital A1, opcional.
- **Aplicativo Android** que captura mesmo sem conexão.
- **Tema claro e escuro**, no computador e no celular.

## Telas

Todas as pessoas, lojas e notas das imagens são fictícias. Clique em uma imagem para ampliar.

### No computador

<a href="docs/telas/computador-inicio.webp"><img src="docs/telas/computador-inicio.webp" alt="Tela inicial com o total do mês e as últimas notas" width="100%"></a>

<table>
  <tr>
    <td width="50%" valign="top" align="center"><b>Capturar</b><br>Arraste, cole ou escolha várias fotos<br><br><a href="docs/telas/computador-capturar.webp"><img src="docs/telas/computador-capturar.webp" alt="Tela de captura com a área para enviar fotos dos cupons" width="100%"></a></td>
    <td width="50%" valign="top" align="center"><b>Cupons</b><br>Busca e filtros por mês e situação<br><br><a href="docs/telas/computador-cupons.webp"><img src="docs/telas/computador-cupons.webp" alt="Lista de cupons com loja, data, valor e situação" width="100%"></a></td>
  </tr>
  <tr>
    <td width="50%" valign="top" align="center"><b>Nota</b><br>Itens, PDF, dados, revisão e histórico<br><br><a href="docs/telas/computador-nota.webp"><img src="docs/telas/computador-nota.webp" alt="Detalhes de uma nota com a lista de itens" width="100%"></a></td>
    <td width="50%" valign="top" align="center"><b>Mês</b><br>Totais, pendências e fechamento<br><br><a href="docs/telas/computador-mes.webp"><img src="docs/telas/computador-mes.webp" alt="Resumo do mês com totais, pendências e tributos declarados" width="100%"></a></td>
  </tr>
  <tr>
    <td width="50%" valign="top" align="center"><b>Entregas</b><br>Links do contador e pacotes gerados<br><br><a href="docs/telas/computador-entregas.webp"><img src="docs/telas/computador-entregas.webp" alt="Lista de links compartilhados com a contabilidade" width="100%"></a></td>
    <td width="50%" valign="top" align="center"><b>Instalação</b><br>Servidor de e-mail, acesso, retenção e mais<br><br><a href="docs/telas/computador-email.webp"><img src="docs/telas/computador-email.webp" alt="Configuração do servidor de e-mail da instalação" width="100%"></a></td>
  </tr>
</table>

<p align="center"><b>Métricas</b><br>Valores por mês, por ano ou entre datas, com filtro por loja<br><br><a href="docs/telas/computador-metricas.webp"><img src="docs/telas/computador-metricas.webp" alt="Métricas do ano com o total, as colunas de cada mês, as lojas e as formas de pagamento" width="100%"></a></p>

### No celular

<table>
  <tr>
    <td width="25%" valign="top" align="center"><b>Entrar</b><br>Acesso à conta<br><br><a href="docs/telas/celular-entrar.webp"><img src="docs/telas/celular-entrar.webp" alt="Tela de entrada no celular" width="200"></a></td>
    <td width="25%" valign="top" align="center"><b>Início</b><br>Total do mês e últimas notas<br><br><a href="docs/telas/celular-inicio.webp"><img src="docs/telas/celular-inicio.webp" alt="Tela inicial no celular" width="200"></a></td>
    <td width="25%" valign="top" align="center"><b>Capturar</b><br>Câmera, fotos ou chave<br><br><a href="docs/telas/celular-capturar.webp"><img src="docs/telas/celular-capturar.webp" alt="Tela de captura no celular" width="200"></a></td>
    <td width="25%" valign="top" align="center"><b>Câmera</b><br>Acha o QR Code sozinha<br><br><a href="docs/telas/celular-camera.webp"><img src="docs/telas/celular-camera.webp" alt="Câmera em tela cheia com o QR Code de um cupom fictício enquadrado" width="200"></a></td>
  </tr>
  <tr>
    <td width="25%" valign="top" align="center"><b>Chave</b><br>Confira e corrija com um toque<br><br><a href="docs/telas/celular-chave.webp"><img src="docs/telas/celular-chave.webp" alt="Editor da chave de acesso no celular" width="200"></a></td>
    <td width="25%" valign="top" align="center"><b>Cupons</b><br>Busca e filtros<br><br><a href="docs/telas/celular-cupons.webp"><img src="docs/telas/celular-cupons.webp" alt="Lista de cupons no celular" width="200"></a></td>
    <td width="25%" valign="top" align="center"><b>Nota</b><br>Itens e valores<br><br><a href="docs/telas/celular-nota.webp"><img src="docs/telas/celular-nota.webp" alt="Itens de uma nota no celular" width="200"></a></td>
    <td width="25%" valign="top" align="center"><b>Detalhes</b><br>Dados e link da SEFAZ<br><br><a href="docs/telas/celular-detalhes.webp"><img src="docs/telas/celular-detalhes.webp" alt="Detalhes da nota com a chave de acesso e o link para a SEFAZ" width="200"></a></td>
  </tr>
  <tr>
    <td width="25%" valign="top" align="center"><b>PDF</b><br>Zoom, giro e tela cheia<br><br><a href="docs/telas/celular-pdf.webp"><img src="docs/telas/celular-pdf.webp" alt="PDF da nota aberto no celular" width="200"></a></td>
    <td width="25%" valign="top" align="center"><b>Meses</b><br>Abertos e fechados<br><br><a href="docs/telas/celular-meses.webp"><img src="docs/telas/celular-meses.webp" alt="Lista de meses no celular" width="200"></a></td>
    <td width="25%" valign="top" align="center"><b>Fechamento</b><br>Totais e pendências<br><br><a href="docs/telas/celular-mes.webp"><img src="docs/telas/celular-mes.webp" alt="Resumo do mês no celular" width="200"></a></td>
    <td width="25%" valign="top" align="center"><b>Métricas</b><br>Valores por período<br><br><a href="docs/telas/celular-metricas.webp"><img src="docs/telas/celular-metricas.webp" alt="Métricas do ano no celular" width="200"></a></td>
  </tr>
</table>

### Portal do contador

<p align="center">O contador abre o pacote do mês pelo link, com um código enviado ao e-mail dele<br><br><a href="docs/telas/celular-portal.webp"><img src="docs/telas/celular-portal.webp" alt="Portal do contador no celular, com os totais e as pendências do mês" width="240"></a></p>

### Tema escuro

<table>
  <tr>
    <td width="76%" valign="top" align="center"><a href="docs/telas/computador-escuro-inicio.webp"><img src="docs/telas/computador-escuro-inicio.webp" alt="Tela inicial no computador, em tema escuro" width="100%"></a></td>
    <td width="24%" valign="top" align="center"><a href="docs/telas/celular-escuro-inicio.webp"><img src="docs/telas/celular-escuro-inicio.webp" alt="Tela inicial no celular, em tema escuro" width="200"></a></td>
  </tr>
</table>

### PDF da nota

A mesma nota nos dois layouts:

<table>
  <tr>
    <td width="50%" valign="top" align="center"><b>Layout NotaX</b><br>Organizado para leitura e conferência<br><br><a href="docs/telas/pdf-notax.webp"><img src="docs/telas/pdf-notax.webp" alt="Primeira página do PDF no layout NotaX" width="100%"></a></td>
    <td width="50%" valign="top" align="center"><b>Layout SEFAZ</b><br>No formato da consulta da SEFAZ<br><br><a href="docs/telas/pdf-sefaz.webp"><img src="docs/telas/pdf-sefaz.webp" alt="Primeira página do PDF no layout SEFAZ" width="100%"></a></td>
  </tr>
</table>

## Instalação

Requisito: [Docker](https://docs.docker.com/get-docker/) com Compose.

```bash
scripts/setup-env.sh   # cria deployments/docker/.env com senhas aleatórias
cd deployments/docker
docker compose -f docker-compose.yml -f docker-compose.dev.yml up -d --build --wait
```

| Endereço | Conteúdo |
|---|---|
| https://localhost:28343 | Aplicação |
| https://localhost:28343/docs/ | Documentação interativa da API |
| http://localhost:28325 | Caixa de testes: os e-mails param aqui e não chegam às pessoas. Usuário `notax`; a senha é a `MAILPIT_PASSWORD` do `.env` |

O navegador alerta sobre o certificado local, que é autoassinado. O banco é preparado sozinho quando a API inicia.

### Atualizar

Faça um [backup](#backup-e-restauração), baixe a nova versão e repita o comando `docker compose … up -d --build --wait`. As mudanças no banco são aplicadas na inicialização.

Se a instalação for antiga e não tiver `APP_SECRET`, acrescente-o a `deployments/docker/.env`, com pelo menos 32 caracteres aleatórios. O ambiente de desenvolvimento também exige a senha da caixa de testes:

```bash
echo "MAILPIT_PASSWORD=$(openssl rand -hex 24)" >> .env   # em deployments/docker
```

## Primeiros passos

1. Abra `/setup` e crie a conta inicial. Ela recebe o papel **develop**, o mais alto da instalação. A página pede um código que só aparece no servidor, com este comando:

   ```bash
   docker exec $(docker ps -qf label=notax.service=api) /server setup-code
   ```

2. Em **Instalação → Notas → Captura**, ligue a busca dos dados na SEFAZ. **Ela vem desligada**, e sem ela a captura apenas identifica a nota, sem itens nem valores.
3. Em **Instalação → E-mail**, configure o servidor SMTP e use os botões de teste. Sem isso, o contador não recebe o código de acesso.
4. Em **Instalação → Acesso**, decida se a tela de entrada mostra "Criar conta", "Esqueci a senha" e, no aplicativo, o endereço do servidor.
5. Em **Workspaces**, ajuste o nome e o logotipo, e convide as pessoas.

## Como usar

### 1. Capturar

| Forma | O que acontece |
|---|---|
| **Câmera** | Abre em tela cheia, com lanterna e zoom quando o aparelho tem. Aponte para o QR Code do cupom. Ela continua aberta: passe um cupom atrás do outro e toque em **Concluir** no fim. O quadro encontra o código e vai até ele. Se ele não ler em alguns segundos, aparece o botão **Tirar foto**: a imagem congela no toque, e o NotaX lê a foto parada. Também dá para apontar para a **Chave de acesso**. Sem uso por 2 minutos, a câmera avisa e fecha sozinha. Caracteres em dúvida aparecem em vermelho: toque para corrigir. Qualquer outro também pode ser trocado, e a chave só é aceita quando a conta dela fecha |
| **Fotos** | Arraste, cole ou escolha várias de uma vez, com um cupom por foto. Aceita JPG, PNG, HEIC, AVIF e WebP. Se o QR Code não ler, o NotaX procura a chave de acesso na mesma foto |
| **Chave de acesso** | Fotografe os números, ou digite os 44 caracteres e escolha **Buscar nota**. Os itens e os valores vêm sozinhos, como no QR Code. Se a SEFAZ não mostrar a nota, dá para consultar com o código da imagem dela, sem sair do NotaX |

Os dados da SEFAZ chegam em segundo plano, uma nota por vez. Em um lote de fotos, uma falha não interrompe as demais, e as fotos com problema ficam no topo da lista. O limite inicial é de 120 capturas por minuto; acima disso, o lote espera e continua.

### 2. Conferir

Em **Cupons** estão todas as notas. Cada uma tem os itens, o PDF, os dados, a revisão e o histórico. O que a nota não informou pode ser preenchido à mão e fica marcado como manual. Dados vindos da SEFAZ não são editáveis.

### 3. Fechar o mês

Em **Meses**, confira os totais e as pendências e feche. O NotaX gera um ZIP:

```text
Minha-Empresa_2026-12_2027-01-05_09h30m00.zip
└── Minha-Empresa/
    ├── 00_Resumo_2026-12.pdf
    ├── 01_Notas_Fiscais/
    │   ├── 2026-12-10_NFCe-1234_Mercado-Exemplo_BRL-57,90.pdf
    │   └── Layout_SEFAZ/        as mesmas notas, no formato da SEFAZ
    ├── 02_Planilhas/            documentos, compras, itens, tributos, pendências e histórico
    └── manifest.json            hash de cada arquivo
```

O pacote é gerado em segundo plano, com o andamento na tela, e não há limite de notas por mês: o que conta é o espaço em disco do servidor. Se o servidor reiniciar no meio, a geração recomeça sozinha.

O download pode trazer o layout NotaX, o da SEFAZ ou ambos. Um pacote gerado não muda: para corrigir, reabra o mês e feche de novo, o que cria outra versão.

### 4. Entregar ao contador

Baixe o ZIP ou crie um link temporário. O contador abre o link, recebe um código por e-mail e vê somente aquele pacote, sem precisar de conta. O link tem validade, limite de acessos e pode ser revogado. Cada acesso fica registrado. Em **Entregas**, proprietários e administradores copiam ou abrem de novo qualquer link ativo, seja quem for que o criou.

### Apagar ou revogar vários de uma vez

Em **Cupons**, **Entregas**, **Usuários**, **Workspaces** e nas sessões do perfil, o ícone de seleção acima da lista permite marcar itens ou escolher todos. Em Cupons e Entregas, "todos" vale para tudo o que atende aos filtros, inclusive o que ainda não foi carregado na tela. O NotaX sempre confirma antes e mostra a quantidade. Notas de meses fechados não são apagadas.

### Acompanhar os valores

Em **Métricas**, escolha um mês, um ano, todos os anos ou duas datas, e filtre por loja ou tipo de nota. A tela mostra o total, a comparação com o período anterior, o valor por dia, semana, mês ou ano, os dias da semana e os horários com mais gasto, onde foi gasto e como foi pago. O horário é o escrito na nota: as que ainda não têm os dados da SEFAZ ficam fora desse gráfico.

- No mês ou ano em andamento, a comparação vai até o mesmo dia do período anterior.
- Notas canceladas ou sem valor ficam fora do total, e a tela diz quantas são.
- Tocar em uma coluna mostra o valor. Dali, dá para abrir o mês dia a dia.

## Papéis e permissões

Na instalação:

| Papel | Alcance |
|---|---|
| **Develop** | Única. Acessa tudo, administra a instalação e é a única que concede superadministrador e usa a demonstração |
| **Superadministrador** | Acessa todos os workspaces, as contas e a instalação. Não altera a develop nem outro superadministrador |

Em cada workspace:

| Permissão | Proprietário | Administrador | Membro | Leitor |
|---|:-:|:-:|:-:|:-:|
| Consultar notas, meses, métricas e pacotes | ✓ | ✓ | ✓ | ✓ |
| Capturar, revisar e apagar notas | ✓ | ✓ | ✓ | |
| Fechar e reabrir meses | ✓ | ✓ | | |
| Compartilhar com a contabilidade | ✓ | ✓ | | |
| Alterar o workspace e ver a auditoria | ✓ | ✓ | | |
| Definir quem acessa | ✓ | | | |

Uma pessoa pode participar de vários workspaces, com um papel diferente em cada um. Removê-la de um deles tira só aquele acesso: a conta e os outros workspaces continuam como estão.

Só a develop apaga um workspace, na lista ou na aba **Geral** dele, e precisa digitar o nome para confirmar. Saem as notas, os meses, os pacotes e os links do contador. As contas das pessoas ficam. Não há como desfazer: antes, faça um [backup](#backup-e-restauração).

## Configuração

### Pela tela

Em **Instalação**, para a develop e os superadministradores:

| Aba | O que configura |
|---|---|
| **Acesso** | Cadastro público, recuperação de senha, sessões, entrada em workspaces e validade dos links e convites |
| **E-mail** | Servidor SMTP e teste de conexão, só para a develop; textos das mensagens com prévia |
| **Notas** | Busca dos dados na SEFAZ, busca automática de NF-e e espaço dos arquivos de cada conta |
| **Limites** | Tentativas de entrada, cadastros, convites, capturas, buscas, fechamentos e downloads |
| **Contador** | Validade, limites e códigos do portal |
| **Retenção** | Por quanto tempo guardar registros |
| **Demo** | Dados de demonstração, só para a develop |

O texto do rodapé e a identificação lateral dos PDFs são configurados em cada workspace.

### Leitura de fotos por IA

Opcional e desligada de início. Quando o aparelho não consegue ler a chave de acesso de uma foto, o NotaX pode pedir a leitura a um serviço de inteligência artificial. A conta develop configura em **Instalação → Notas → Leitura por IA**:

1. Escolha o provedor: **OpenAI**, **Claude** ou outro compatível com a API da OpenAI. Só um fica ativo por vez.
2. A URL e o modelo de melhor custo já vêm preenchidos. Dá para escolher outro da lista ou digitar o nome.
3. Cole o token da API e toque em **Testar**: o NotaX envia um cupom fictício e confere endereço, token e modelo de uma vez.
4. Salve. **Remover chave** apaga o token e desliga a leitura.

O token fica cifrado no banco e nunca volta para a tela. Com a câmera aberta, a leitura é ao vivo: se o aparelho não ler em poucos segundos, o NotaX envia um quadro quando a imagem está parada e nítida, sem insistir na mesma cena. O botão **IA** da câmera desliga isso. Só as fotos e os quadros que o aparelho não conseguiu ler são enviados, a tela de captura avisa para qual serviço, e o NotaX não as guarda. O uso é cobrado pelo provedor na sua conta; o limite por pessoa fica em **Instalação → Limites → Uso**. A URL precisa ser pública e em HTTPS.

### Por variáveis de ambiente

Ficam em `deployments/docker/.env`. O modelo é o `.env.example`.

| Variável | Uso |
|---|---|
| `POSTGRES_PASSWORD`, `DRAGONFLY_PASSWORD` | Senhas internas. Só letras e números |
| `APP_SECRET` | Pelo menos 32 caracteres. Protege os códigos do contador e cifra os links dele, os certificados digitais, a senha do SMTP e o token da leitura por IA |
| `SITE_ADDRESS`, `APP_URL` | Domínio e endereço público, com `https://` |
| `BIND_ADDRESS`, `HTTP_PORT`, `HTTPS_PORT` | Onde o proxy escuta. Padrão: `127.0.0.1`, 28380 e 28343 |
| `TRUSTED_PROXIES` | Endereços de outro proxy ou CDN na frente, separados por espaço. Padrão: nenhum |
| `MAILPIT_PORT`, `MAILPIT_PASSWORD` | Porta e senha da caixa de testes. Porta padrão: 28325 |
| `API_MEMORY`, `API_GOMEMLIMIT` | Memória máxima da API e a partir de quanto ela a libera. Padrão: `1536m` e `1200MiB`. Mude as duas juntas |
| `SMTP_HOST`, `SMTP_PORT`, `SMTP_TLS`, `SMTP_USER`, `SMTP_PASSWORD`, `SMTP_FROM` | Servidor de e-mail usado enquanto nada for salvo na tela. `SMTP_TLS` aceita `starttls`, `tls` ou `none` |

**Guarde uma cópia do `APP_SECRET`.** Se ele mudar, será preciso cadastrar de novo os certificados, a senha do SMTP e o token da leitura por IA.

## Demonstração

Cria contas, workspaces, notas, meses e links fictícios, para mostrar ou testar o sistema. A conta develop faz isso em **Instalação → Demo**, ou pelo terminal:

```bash
scripts/demo.sh criar      # cria e mostra as contas, com uma senha sorteada
scripts/demo.sh ver        # mostra se existe e o que contém
scripts/demo.sh recriar    # apaga e cria de novo, com as datas de hoje
scripts/demo.sh apagar     # apaga tudo da demonstração, e só dela
```

- `--senha` define a senha das contas, com pelo menos 10 caracteres.
- Se uma conta real tiver incluído notas em um workspace da demonstração, `apagar` para e avisa. `--forcar` apaga essas notas também.
- Nada é consultado na SEFAZ, e nenhuma conta fictícia administra a instalação.

## Backup e restauração

São necessárias três partes: o banco, os arquivos e o `.env`, sem o qual os dados cifrados não abrem. Execute em `deployments/docker`:

```bash
umask 077
destino=~/notax-backup/$(date +%F-%H%M) && mkdir -p "$destino"
docker compose exec -T postgres pg_dump -U notax -Fc notax > "$destino/notax.dump"
docker run --rm -v notax_fiscal_files:/data:ro alpine tar -cz -C /data . > "$destino/notax-arquivos.tar.gz"
cp .env "$destino/notax.env"
```

Os arquivos ficam fora da pasta do projeto, para não irem parar em um commit. Guarde as três cópias fora do servidor e em local protegido: elas contêm dados fiscais e senhas.

Para restaurar em uma instalação com o mesmo `.env`. **O conteúdo atual do banco é substituído:**

```bash
origem=~/notax-backup/AAAA-MM-DD-HHMM   # a pasta do backup
docker compose stop api
docker compose exec -T postgres pg_restore -U notax -d notax --clean --if-exists < "$origem/notax.dump"
docker run --rm -i -v notax_fiscal_files:/data alpine tar -xz -C /data < "$origem/notax-arquivos.tar.gz"
docker compose start api
```

Não há backup automático: agende esses comandos no servidor.

## Produção

Se você usa o Coolify, siga a seção [Coolify](#coolify). Os passos abaixo são para um servidor sem ele.

Para colocar o NotaX em um servidor próprio, crie a conta inicial antes de abri-lo à internet. Ela tem o papel mais alto, e o código de instalação impede que outra pessoa a crie no seu lugar.

1. No servidor, execute `scripts/setup-env.sh` e preencha as variáveis `SMTP_*` do `.env`. Não mude as de endereço ainda: o padrão só aceita acessos do próprio servidor.
2. Suba, em `deployments/docker`, **sem** o arquivo de desenvolvimento, que desviaria os e-mails para a caixa de testes:

   ```bash
   docker compose up -d --build --wait
   ```

3. No seu computador, abra um túnel com `ssh -L 28343:localhost:28343 usuario@servidor`, acesse https://localhost:28343/setup e crie a conta com o código mostrado no servidor por `docker compose exec api /server setup-code`.
4. Em **Instalação → Acesso**, desligue "Criar conta" se só convidados devem entrar. Em instalações novas, ela vem ligada.
5. Aponte um domínio para o servidor e libere as portas 80 e 443.
6. No `.env`, defina `SITE_ADDRESS=notas.exemplo.com`, `APP_URL=https://notas.exemplo.com`, `BIND_ADDRESS=0.0.0.0`, `HTTP_PORT=80` e `HTTPS_PORT=443`, e repita o comando do passo 2. O certificado HTTPS é emitido automaticamente.
7. Agende o backup e teste uma restauração.
8. Ajuste, em **Instalação**, o espaço por conta e os limites de uso.

Se houver outro proxy ou CDN na frente, todas as pessoas parecerão vir do mesmo endereço e dividirão os limites. Informe os endereços dele em `TRUSTED_PROXIES`, no `.env`, separados por espaço.

## Coolify

O Coolify cuida do domínio, do HTTPS e das senhas, então não há `.env` para criar. Ele usa um arquivo próprio, o `deployments/coolify/docker-compose.yml`.

1. Aponte o domínio para o servidor do Coolify.
2. Crie um recurso a partir do repositório público `https://github.com/dansp89/notax`, ramo `main`, e preencha:

   | Campo | Valor |
   |---|---|
   | Build Pack | `Docker Compose` |
   | Base Directory | `/` |
   | Docker Compose Location | `/deployments/coolify/docker-compose.yml` |

   **Confira o Build Pack antes do primeiro deploy.** Com Railpack ou Nixpacks, o Coolify compila só as telas e mostra o deploy como concluído, mas o site não abre. Com o valor certo, aparecem cinco serviços: `proxy`, `web`, `api`, `postgres` e `dragonfly`.

3. Em **Domains**, informe o domínio só no serviço **proxy**, com a porta interna 80: `https://notas.exemplo.com:80`. As pessoas acessam sem o `:80`. Apague o endereço `sslip.io`, se o Coolify tiver criado um, e deixe os outros serviços sem domínio.
4. Em **Environment Variables**, defina `APP_URL=https://notas.exemplo.com`, sem porta nem barra no fim. As senhas `SERVICE_PASSWORD_*` são geradas pelo Coolify: não as altere depois da primeira instalação.
5. Clique em **Deploy**. A primeira vez demora mais, porque as imagens são compiladas no servidor.
6. No terminal do servidor (o do contêiner da API não abre, porque a imagem dela não tem shell), veja o código de instalação:

   ```bash
   docker exec $(docker ps -qf label=notax.service=api) /server setup-code
   ```

7. Abra `https://notas.exemplo.com/setup`, crie a conta inicial e siga os [primeiros passos](#primeiros-passos).

As demais [variáveis](#por-variáveis-de-ambiente), como `SMTP_*` e `API_MEMORY`, também podem ser definidas no Coolify. As de endereço (`SITE_ADDRESS`, `BIND_ADDRESS` e portas) não são usadas ali. Deixe desligada a opção "Connect to predefined network", para que os serviços não se misturem com os de outros projetos.

Se o domínio passar por uma CDN, como a Cloudflare com a nuvem laranja, as pessoas parecerão vir dos endereços dela e dividirão os limites de acesso. O mais simples é deixar o registro como **DNS only** (nuvem cinza). Para manter a CDN, informe os [endereços dela](https://www.cloudflare.com/ips/) nos dois lugares:

- no Traefik do Coolify, em `forwardedHeaders.trustedIPs` das entradas `http` e `https`, separados por vírgula;
- na variável `TRUSTED_PROXIES` do NotaX, separados por espaço e depois de `private_ranges`.

### Se o deploy no Coolify não funcionar

| Sintoma | O que fazer |
|---|---|
| O log cita Railpack ou Nixpacks, ou avisa `No start command detected` | O Build Pack está errado. Em **Configuration → General**, troque para `Docker Compose`, preencha os campos do passo 2, salve, recarregue o arquivo Compose e refaça os passos 3 a 5. Se não for possível trocar, crie outro recurso |
| O deploy para e pede `APP_URL` | Defina a variável, como no passo 4 |
| "No available server", "This site is not available at the moment" ou erro 502, 503 ou 504 | Veja se os cinco serviços estão rodando e se o domínio está só no `proxy`, com `:80`. O domínio usado antes de trocar o Build Pack não passa sozinho para o `proxy`: preencha-o de novo e refaça o deploy |
| Os links dos e-mails abrem o endereço errado | `APP_URL` precisa ser o endereço público, com `https://` e sem porta. Corrija e refaça o deploy |
| O comando do código responde que falta um argumento | O contêiner da API não está rodando. Veja os registros do serviço `api` no Coolify |

### Backup no Coolify

No terminal do servidor:

```bash
umask 077
destino=~/notax-backup/$(date +%F-%H%M) && mkdir -p "$destino"
docker exec $(docker ps -qf label=notax.service=postgres) pg_dump -U notax -Fc notax > "$destino/notax.dump"
docker run --rm --volumes-from $(docker ps -qf label=notax.service=api):ro alpine tar -cz -C /data/files . > "$destino/notax-arquivos.tar.gz"
```

Copie também as variáveis da tela **Environment Variables**, principalmente `SERVICE_PASSWORD_64_APPSECRET`, sem a qual os dados cifrados não abrem. Guarde tudo fora do servidor.

Para restaurar em uma instalação com as mesmas variáveis. **O conteúdo atual do banco é substituído:**

```bash
origem=~/notax-backup/AAAA-MM-DD-HHMM   # a pasta do backup
api=$(docker ps -qf label=notax.service=api)
docker stop $api
docker exec -i $(docker ps -qf label=notax.service=postgres) pg_restore -U notax -d notax --clean --if-exists < "$origem/notax.dump"
docker run --rm -i --volumes-from $api alpine tar -xz -C /data/files < "$origem/notax-arquivos.tar.gz"
docker start $api
```

## Aplicativo móvel

```bash
scripts/build-android.sh            # APK de desenvolvimento
scripts/build-android.sh apk        # APK assinado, para instalar direto no celular
scripts/build-android.sh release    # AAB para a loja
```

Requer Docker e [Bun](https://bun.sh). O resultado fica em `apps/mobile/android/app/build/outputs`. Funciona a partir do Android 8.

- **Servidor:** na primeira abertura, o aplicativo pede o endereço, que precisa usar HTTPS com certificado válido. `NOTAX_SERVER=https://…` na compilação já deixa um endereço definido.
- **Atualizar:** puxe a tela para baixo e solte.
- **Sem conexão:** as capturas ficam no aparelho e são enviadas quando a conexão volta, com o aplicativo aberto.
- **Assinatura:** para o APK assinado e para a loja, defina `NOTAX_KEYSTORE`, `NOTAX_KEYSTORE_PASSWORD`, `NOTAX_KEY_ALIAS` e `NOTAX_KEY_PASSWORD`. Nunca coloque a chave no repositório e guarde uma cópia dela com a senha: o Android só aceita atualizar o aplicativo com a mesma chave.
- **Atualização:** aumente `VERSION` em `apps/web/src/version.ts` antes de compilar. O site e o aplicativo usam esse mesmo número.

Se ainda não tiver uma chave, crie uma com o `keytool`, que vem com o Java, e guarde-a fora do projeto:

```bash
keytool -genkeypair -keystore ~/notax.jks -alias notax -keyalg RSA -keysize 4096 -validity 10950
```

Para testar com o ambiente local em um aparelho ligado por USB:

1. Em `deployments/docker`, extraia o certificado: `docker compose cp proxy:/data/caddy/pki/authorities/local/root.crt notax-ca.crt`
2. Copie-o para o aparelho e instale-o como certificado de CA nas configurações de segurança. Só a versão de desenvolvimento o aceita.
3. Execute `adb reverse tcp:28343 tcp:28343` e use o endereço `https://localhost:28343`.
4. Ao terminar os testes, remova o certificado do aparelho.

O projeto iOS existe, mas ainda não foi compilado nem testado. Ele exige um Mac com Xcode: rode `bun run --cwd apps/mobile sync` e abra `apps/mobile/ios/App/App.xcodeproj`.

## Desenvolvimento

Requisitos: Docker e [Bun](https://bun.sh). O Go roda em contêiner.

```bash
bun install
bun run dev            # interface em http://localhost:28373, usando a API do Docker
bun run check          # contrato, tipos e testes do frontend
scripts/test-api.sh    # testes da API com PostgreSQL e Dragonfly descartáveis
bun run contracts      # gera os tipos após alterar packages/contracts/openapi.yaml
```

`scripts/test-api.sh -run NomeDoTeste` executa só uma parte.

| Diretório | Conteúdo |
|---|---|
| `services/api` | API, regras fiscais e migrations |
| `apps/web` | Interface |
| `apps/mobile` | Aplicativo Android e iOS |
| `packages/contracts` | Contrato OpenAPI e tipos gerados |
| `packages/ui` | Componentes reutilizáveis |
| `deployments/docker` | Compose, imagens e proxy |
| `docs/architecture` | Decisões de arquitetura |
| `docs/telas` | Imagens deste README, com dados fictícios |
| `scripts` | Instalação, demonstração, testes e compilação |

As decisões técnicas e os motivos de cada uma estão na [arquitetura](docs/architecture/arquitetura.md).

## Problemas comuns

| Sintoma | O que fazer |
|---|---|
| A nota fica como "Só identificada" | Confira se a busca na SEFAZ está ligada em **Instalação → Notas → Captura**. Na nota, use **Buscar de novo na SEFAZ** |
| "Nenhum QR Code encontrado" | Aproxime o código, evite reflexos ou fotografe a chave de acesso, na aba **Chave** |
| O e-mail não chega | Veja em **Instalação → E-mail** qual servidor está em uso e envie um teste. No ambiente de desenvolvimento, os e-mails ficam em http://localhost:28325 |
| A nota é de outro estado | Ainda não é atendida. Você pode [ajudar a incluir o seu estado](#ajude-a-incluir-o-seu-estado) |
| O aplicativo não encontra o servidor | O endereço precisa usar HTTPS com certificado válido e ser acessível pelo celular |
| O mês não aceita alterações | Ele está fechado. Reabra-o em **Meses** |

Para ver os registros da API, em `deployments/docker`: `docker compose logs -f api`.

## Segurança e privacidade

- Senhas são guardadas só como hash. Certificados digitais, a senha do SMTP, o token da leitura por IA e os links do contador ficam cifrados.
- Os arquivos fiscais são privados e só saem com autorização.
- Links e códigos valem por tempo limitado, e os códigos são guardados só como hash. Mostrar de novo um link do contador fica na auditoria.
- As alterações importantes ficam na auditoria, com autor e horário.
- Os registros da aplicação não levam senhas, códigos nem o conteúdo das notas.

Encontrou uma falha? Avise em particular, como explica o [SECURITY.md](SECURITY.md), e não em uma issue pública.

Os cupons podem conter dados pessoais. Quem instala o NotaX responde por eles, inclusive perante a LGPD.

## Limitações

- Só NFC-e do Amazonas. A NF-e entra apenas pela busca automática com certificado digital.
- A consulta depende do site da SEFAZ-AM, que pode mudar ou ficar fora do ar. As condições de uso automatizado ainda não foram confirmadas com o órgão.
- Itens e valores não são lidos da foto: ela serve para achar o QR Code ou a chave de acesso, e um dos dois precisa estar legível.

## Ajude a incluir o seu estado

O NotaX só atende o Amazonas porque faltam cupons dos outros estados para desenvolver e testar. Cada SEFAZ tem o próprio endereço e a própria página de consulta, e é preciso ver exemplos reais para saber como lê-los.

**[Enviar um cupom de outro estado](<https://github.com/dansp89/notax/issues/new?template=outro-estado.yml>)** (é preciso ter conta no GitHub)

O que ajuda, do mais ao menos útil:

1. O endereço completo do QR Code. Leia-o com a câmera do celular e copie o endereço.
2. A página da SEFAZ que ele abre, salva pelo navegador ou em imagem.
3. A informação de que a página mostra os itens direto, pede uma verificação ou exige login.

> **O envio é público.** Mande só compras suas e **sem CPF na nota**. Com o endereço do QR Code, qualquer pessoa vê a loja, os itens, os valores e a data. Se preferir não publicar a compra, responda só às perguntas do formulário.

Os cupons recebidos servem para entender o formato. Os testes que entram no repositório usam dados fictícios. O envio não garante o suporte: alguns estados podem não permitir a leitura automática.

## Contribuir

1. Crie um ramo e faça uma mudança por vez.
2. Acrescente testes e rode `bun run check` e `scripts/test-api.sh`.
3. Se mudar a API, atualize `packages/contracts/openapi.yaml` e rode `bun run contracts`.
4. Use somente dados fictícios em testes e exemplos. Nunca inclua notas, certificados ou senhas reais.

## Licença

[MIT](LICENSE)

A leitura de fotos HEIC usa a biblioteca [libheif-js](https://github.com/catdad-experiments/libheif-js), sob a LGPL-3.0. Ela é distribuída sem alterações, em um arquivo separado, carregado só quando uma foto precisa dele.

A chave de acesso é lida da foto pela [Tesseract.js](https://github.com/naptha/tesseract.js), sob a Apache-2.0. Ela roda no aparelho. A foto só sai dele se a instalação tiver a [leitura por IA](#leitura-de-fotos-por-ia) ligada.
