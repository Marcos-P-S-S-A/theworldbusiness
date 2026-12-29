# Arquitetura — TheWorldBusiness

Documento de referência técnica do novo sistema do TheWorldBusiness: backend em **Go**, aplicativo em **Flutter**, motor de conversa com **LLM local via Ollama** e infraestrutura no servidor próprio compartilhado com o Sistema (Django/PostgreSQL).

Atende à demanda **4.1.1-1** do *Planejamento Estratégico — The World Business*: “Definir a arquitetura do novo sistema (API Go + app Flutter) e a estrutura dos repositórios”.

---

## 1. Objetivo e escopo

O TheWorldBusiness é um SaaS em que uma empresa treina o próprio **agente de IA** (sem escrever código), publica-o nos canais oficiais da Meta — **WhatsApp, Messenger e Instagram** — e no **widget do site**, e passa a atender e vender 24 horas por dia.

Escopo do novo sistema:

- **Cadastro e acesso**: conta, empresa (segmento CNAE entre as 1.332 subclasses do IBGE, estado e municípios), autenticação.
- **Agente**: persona, regras de atendimento (modalidades, dias e horários, duração padrão, antecedência mínima, limites), instruções, manual em PDF e catálogo (serviços e produtos com tipo, preço, duração e link).
- **Wizard de 9 passos** no app Flutter: Negócio, Agente, Atendimento, Vendas, Catálogo, Instruções, Contato, Teste e Canais/Ativar agente.
- **Motor de conversa**: saudação com lista de preços, cotação de um ou vários itens pelo catálogo, condução ao agendamento/compra, transferência para atendimento humano com link direto de WhatsApp, histórico de 40 turnos por canal.
- **Canais**: integração oficial pela Graph API (OAuth), webhook com assinatura de segurança e idempotência; widget do site ativo por padrão.
- **Assinatura e faturamento**: planos mensal (R$ 199,90/mês) e anual (R$ 149,90/mês, pago pelo ano inteiro), upgrade a qualquer momento sem perda do tempo já pago, cobrança recorrente via **Efí Pay** (PIX/cartão) e **gating de status** — agente sem assinatura ativa não atende.
- **App Flutter** (Android, iOS e web): cadastro/login, wizard, painel do empresário e experiência do cliente.

Fora de escopo do novo backend (mas considerado nas integrações): o site institucional/home com CMS (o site atual, incluindo a ligação das seções da home no CMS e a correção de links mortos, segue como sistema à parte — demanda 4.1.1-14) e o Sistema (Django), que roda no mesmo servidor.

---

## 2. Restrições e princípios

| Restrição | Implicação na arquitetura |
|---|---|
| Servidor próprio, compartilhado com o Sistema (Django/PostgreSQL) | Ubuntu 24.04 LTS, Docker + Docker Compose, Nginx como proxy reverso e Cloudflare; domínio/subdomínio próprio do backend; portas publicadas apenas em `127.0.0.1`. |
| 30 GB de RAM e um único computador (do fundador) | Poucos serviços, binário Go único por processo, PostgreSQL enxuto; LLM local no Ollama como serviço à parte. |
| RTX 3060 12 GB “a ser adquirida” — **última demanda** | O motor isola o acesso ao LLM atrás de interfaces (`llm.Client` / `Respondedor`): o cliente HTTP do Ollama já está implementado (4.1.1-4) e só é ligado quando `OLLAMA_MODEL` é definido; até lá o motor funciona com o fallback determinístico (catálogo + regras), sem mudar o restante. |
| Novo sistema greenfield, sem depender do código legado (Django) | Nada de reaproveitar models/views Django; o legado serve apenas como referência de comportamento e de regras de negócio. |
| LGPD e regras das lojas (Apple/Google) | Consentimento, política de privacidade/termos, Data Safety/Privacy Labels, identificação clara do bot, compra in-app observada no app. |
| Equipe de uma pessoa | Monorepo, biblioteca padrão do Go onde for possível, poucas dependências, CI simples e deploy reproduzível. |

---

## 3. Visão geral

```
                      ┌──────────────────────────────┐
   Flutter app  ─────▶│  API Go (HTTP/JSON, /v1)     │◀───── Nginx + Cloudflare
   (Android/iOS/web)  │  cmd/api                     │
                      └───────┬──────────┬───────────┘
                              │          │
                    ┌─────────▼───┐  ┌───▼─────────────┐
                    │ PostgreSQL  │  │ Ollama (LLM)    │
                    │ 16          │  │ HTTP local      │
                    └─────────▲───┘  └───▲─────────────┘
                              │          │
                      ┌───────┴──────────┴───────────┐
   Worker Go  ───────▶│  cmd/worker (jobs)           │
   (jobs, retentativas)└───────┬──────────┬───────────┘
                              │          │
              ┌───────────────▼──┐  ┌────▼─────────────┐
              │ Meta Graph API   │  │ Efí Pay          │
              │ WhatsApp/Messenger│ │ PIX/cartão       │
              │ Instagram        │  │ (webhooks)       │
              └────────▲─────────┘  └────▲─────────────┘
                       │ webhooks        │ webhooks
              ┌────────┴─────────────────┴────────┐
              │ Canais de entrada da API Go       │
              │ /webhooks/meta  /webhooks/efipay  │
              │ widget do site (JS + /v1/widget)  │
              └───────────────────────────────────┘
```

O **site institucional** (`www.theworldbusiness.com.br`, CMS atual) permanece independente: continua servindo a home, o funil e o link para as lojas; o backend novo expõe a API e recebe os webhooks. O widget do site é um script JS embutido pelo cliente que conversa com a API pública de widget.

---

## 4. Componentes

### 4.1 Backend Go (`backend/`)

- **`cmd/api`** — servidor HTTP/JSON, rotas `/v1/*` (autenticadas) e endpoints públicos (`/healthz`, `/readyz`, webhooks, widget).
- **`cmd/worker`** — processos assíncronos e periódicos: manutenção da assinatura recorrente (expiração de assinaturas vencidas e geração da cobrança PIX de renovação, a cada 10 minutos — 4.1.1-6); retentativas de envio Meta e limpeza de idempotência entram nas próximas fases.
- **`cmd/migrate`** — aplica as migrações SQL versionadas de `backend/migrations/` (embutidas no binário com `//go:embed`) e encerra; roda antes de `api`/`worker` no deploy (`depends_on: service_completed_successfully`).

Decisões de implementação:

| Tema | Decisão |
|---|---|
| Roteamento HTTP | `net/http` (ServeMux com padrões de método, Go 1.22+), sem framework pesado; middlewares próprios (recuperação de pânico, `X-Request-ID`, cabeçalhos de segurança, log estruturado com `log/slog`, CORS restrito a `FRONTEND_URL` nas rotas do app e `Access-Control-Allow-Origin: *` em `/widget.js` e `/v1/widget/*`, autenticação Bearer). |
| Banco | PostgreSQL 16, banco e usuário próprios (`theworldbusiness`), isolados do Sistema; pool `pgx/v5`; migrações SQL versionadas embutidas (`//go:embed`) com runner próprio em `internal/database` (advisory lock, transação por arquivo, registro em `schema_migrations`). Em desenvolvimento o container publica `127.0.0.1:5433` no host para não conflitar com o PostgreSQL do Sistema (5432). |
| Autenticação | E-mail + senha (argon2id em formato PHC); access token JWT HS256 (implementado com a biblioteca padrão) de 15 minutos; refresh token opaco de 30 dias, rotativo e revogável, armazenado só como hash SHA-256; papéis `empresario` e `admin`. |
| Erros/JSON | Respostas JSON com envelope de erro consistente (`{"erro": {"codigo": "...", "mensagem": "...", "campos": {...}?}}`), status HTTP adequados (`validacao` 422 com erros por campo, `credenciais_invalidas`/`refresh_invalido`/`token_invalido`/`token_ausente` 401, `assinatura_inativa` 402, `agente_nao_encontrado`/`canal_nao_encontrado`/`widget_nao_encontrado` 404, `email_em_uso`/`limite_catalogo`/`nome_duplicado`/`empresa_nao_cadastrada`/`canal_em_uso`/`canal_widget_protegido` 409, `agente_nao_publicado`/`assinatura_invalida`/`verificacao_invalida` 403, `meta_nao_configurada`/`servico_indisponivel` 503, `meta_oauth_falhou` 502). |
| Configuração | Variáveis de ambiente carregadas em `internal/config`; nenhum segredo no repositório (`.env` fora do Git; `.env.example` versionado). `JWT_SECRET` é obrigatório em produção; em desenvolvimento, ausente, a API usa um segredo aleatório efêmero e avisa no log. `TOKEN_ENCRYPTION_KEY` também é obrigatória em produção (cifra as credenciais dos canais); em desenvolvimento, vazia, usa a chave fixa `config.ChaveCifraDesenvolvimento` e avisa no log. |
| Observabilidade | Logs JSON em `stdout` (slog), request id por requisição, `/healthz` (vivo) e `/readyz` (pronto: ping no pool PostgreSQL feito a cada chamada). |

### 4.2 Motor de conversa e LLM local

- O **motor** (`internal/motor`) orquestra cada mensagem recebida: carrega agente, regras, empresa, catálogo, manual PDF e histórico; monta o contexto (`Contexto`) e produz a resposta através da interface `Respondedor`.
- **Implementado (4.1.1-3/4)**:
  - **`Deterministico`** — saudação com apresentação e lista de preços, orçamento de um ou vários itens do catálogo (nome normalizado sem acento, duração, link e total), gatilhos de preço/tabela e transferência para atendimento humano com link direto `https://wa.me/<dígitos>`. É o fallback e o respondedor padrão quando `OLLAMA_MODEL` está vazio.
  - **`LLM`** (`internal/motor/llm.go` + `prompt.go`) — monta o prompt do sistema com a persona, as regras do wizard (modalidades, dias e horários por dia, tipos de produto, `regras_limite`), o catálogo ativo com preços, o trecho do **manual PDF** extraído por `internal/pdftext` (até 8.000 caracteres, cache em memória por SHA-256 do conteúdo) e o link de transferência; envia sistema + últimas 40 mensagens do histórico (`internal/conversa`) + mensagem atual pelo cliente do **Ollama**.
  - **`internal/llm`** — cliente HTTP do Ollama com a biblioteca padrão: `POST /api/chat` com `stream: false` (`temperature` 0.4, `num_predict` 600, `num_ctx` 8192), timeout de 90 s por tentativa e até 2 tentativas em erro de rede/HTTP 5xx (sem repetir em 4xx); `GET /api/tags` permite conferir o modelo no arranque (a API só avisa no log e continua no ar).
  - **Validação da resposta e fallback** — blocos de raciocínio de modelos locais e aspas envolventes são removidos; todo valor `R$` citado precisa existir no catálogo ou em somas de itens ativos e todo link precisa ser do catálogo ou o de transferência; em falha do Ollama, timeout, resposta vazia ou dado inventado, o `Deterministico` responde e um aviso é registrado no log (sem conteúdo da mensagem). Mensagem vazia (saudação inicial) é sempre determinística, para garantir a lista de preços exata.
  - **Seleção por ambiente** — `OLLAMA_MODEL` definido liga o respondedor `LLM`; vazio mantém apenas o determinístico. `OLLAMA_URL` padrão `http://localhost:11434` (no Compose, `http://host.docker.internal:11434`).
- Regras do motor que valem independentemente do provedor: cotação de um ou vários itens; saudação com lista de preços; encaminhamento para agendamento/compra; transferência ao humano com link direto de WhatsApp; janela de **40 turnos por canal**; registro de todas as mensagens (entrada e saída) em `mensagens`.
- O agente só responde se a assinatura estiver ativa (gating verificado antes de publicar e em cada ciclo do worker).

### 4.3 Canais Meta e widget do site

- **Implementado (4.1.1-5)**:
  - **`internal/meta`** — cliente da Graph API (`v21.0` por padrão, URL e versão configuráveis): URL do login oficial (`dialog/oauth`), troca do `code` por token de curta duração e depois de longa duração (`fb_exchange_token`), descoberta de páginas (`me/accounts`, com `instagram_business_account`), contas WhatsApp (`me/whatsapp_business_accounts` + `phone_numbers`) e inscrição do app no webhook (`{page-id}/subscribed_apps` com `messages,messaging_postbacks` e `{waba-id}/subscribed_apps`); envio de texto (Messenger/Instagram `POST /{page|ig}/messages` e WhatsApp `POST /{phone_number_id}/messages`); verificação de assinatura `X-Hub-Signature-256` (HMAC-SHA256 do corpo com `META_APP_SECRET`, comparação em tempo constante) e interpretação do payload em eventos idempotentes.
  - **`internal/canais`** — OAuth e webhook da Meta e widget do site. Credenciais dos canais (`{token, nome}` em JSON) cifradas com AES-256-GCM (`TOKEN_ENCRYPTION_KEY`: 64 hex, base64 de 32 bytes ou 32 bytes; nonce aleatório por gravação). O `state` do OAuth é assinado (HMAC-SHA256 derivado da chave de cifra), guarda usuário/agente e expira em 15 minutos, sem tabela extra. No callback: valida state, posse e assinatura ativa; troca o code; descobre as contas; inscreve o webhook; e grava os canais numa transação (reconexão do mesmo agente atualiza; canal externo de outro agente → `409 canal_em_uso` sem gravar nada; falha de inscrição deixa o canal com status `erro`).
  - **Webhook da Meta** — `GET /webhooks/meta` confere `hub.mode`/`hub.verify_token`/`hub.challenge` (modo inválido → `400 modo_invalido`; token errado ou vazio → `403 verificacao_invalida`). `POST /webhooks/meta` aceita corpo até 2 MB: assinatura inválida → `403 assinatura_invalida`; payload inválido → `400 payload_invalido`. Cada evento é registrado em `webhook_eventos` (`origem = "meta"`, chave `msg:<id>` da mensagem ou hash dos eventos ignorados) antes de processar; reentrega vira duplicado e não gera nova resposta nem novo envio. Para mensagens de texto: procura o canal por (tipo, identificador externo), exige agente `publicado` e assinatura ativa (senão o evento é registrado como ignorado), registra a entrada `recebida`, chama o motor com o histórico da conversa (janela de 40 turnos), registra a saída como `pendente` e envia pela Graph API de forma síncrona, atualizando o status para `enviada` ou `erro`. Falha de envio não derruba o webhook (responde 200; a mensagem fica `erro` para retentativa assíncrona na fase do worker). Eventos sem texto (status, mídia, eco, postback) são registrados e ignorados. Em erro interno, o evento é removido de `webhook_eventos` (para a Meta reenviar) e a API responde 500.
  - **Widget do site** — `GET /widget.js` (JavaScript embutido no backend; botão flutuante + painel de chat, contato por `localStorage`, POST para `/v1/widget/{chave}/mensagens`) e API pública por chave (`canais.identificador_externo` do canal `widget`, 64 hex gerados ao criar o agente; a migração `0003_widget_chaves` preenche agentes criados antes). Atende só agente `publicado` e com assinatura ativa (`403 agente_nao_publicado`, `402 assinatura_inativa`), valida mensagem (1–2000 caracteres) e contato (`[A-Za-z0-9._-]`, até 80; padrão `visitante`), responde pelo motor com o histórico e grava entrada `recebida` + saída `entregue`. O canal `widget` nasce conectado e não pode ser desconectado (`409 canal_widget_protegido`).
  - **Rotas de gestão** — `GET /v1/agentes/{id}/canais` (lista sem credenciais), `POST /v1/agentes/{id}/canais/meta` (devolve `{"url": ...}` do login oficial; exige assinatura ativa e `META_APP_ID`/`META_APP_SECRET`, senão `402 assinatura_inativa`/`503 meta_nao_configurada`), `GET /v1/canais/meta/callback` (retorno do OAuth) e `DELETE /v1/canais/{canalId}`.
- **Implementado (4.1.1-8) — experiência do cliente (widget/app)**:
  - **`internal/agendamento`** — vitrine pública do agente, horários livres e marcação de horários. A chave do widget é resolvida por `canais.Service.ResolverWidget` (mesmo gating do chat: widget conectado, agente `publicado` e assinatura ativa → `404 widget_nao_encontrado`, `403 agente_nao_publicado`, `402 assinatura_inativa`).
  - **`GET /v1/widget/{chave}`** — vitrine: nome/apresentação do agente, nome da empresa, catálogo **ativo** (id, nome, tipo, preço, duração/unidade, link) e configuração pública da agenda (`habilitado`, dias de funcionamento e horários por dia; `habilitado` só com `realiza_agendamentos` + `gerencia_agenda` + dias/horários).
  - **`GET /v1/widget/{chave}/horarios?item_id=&data=AAAA-MM-DD`** — horários livres do dia: grade gerada a partir da abertura até o fechamento, avançando pela duração do item (minutos ou horas; durações em dias, como produto virtual, não são agendáveis), pulando o intervalo e horários já passados, e removendo conflitos com agendamentos confirmados. Dia sem funcionamento → lista vazia.
  - **`POST /v1/widget/{chave}/agendamentos`** — corpo `{item_id, data, hora_inicio, cliente_nome, cliente_contato, observacao?}`; valida campos (`422 validacao`), data a partir de hoje e horário pertencente à grade do item (`422 hora_inicio`), conflito com agendamento confirmado (`409 horario_indisponivel`, inclusive corrida na gravação pelo índice único parcial), e grava em `agendamentos` com `hora_fim = hora_inicio + duração` e `status = confirmado`.
  - **Persistência** — migração `0004_agendamentos.sql`: tabela `agendamentos` (agente, item com `ON DELETE SET NULL` + `item_nome` snapshot, cliente, data, hora_inicio/hora_fim, status `confirmado`/`cancelado`/`concluido`, observação) com índice único parcial `(agente_id, data, hora_inicio) WHERE status = 'confirmado'`. Gestão interna dos agendamentos (cancelar/concluir/painel) fica para as próximas fases.
- **A fazer nas próximas fases**: retentativa assíncrona no `cmd/worker` das respostas com status `pendente`/`erro`, atualização de status por eventos de entrega/leitura da Meta e gestão interna dos agendamentos.

### 4.4 Assinatura e faturamento

- **Planos**: `mensal` (R$ 199,90/mês, cobrado mês a mês) e `anual` (R$ 149,90/mês, pago pelo ano inteiro — R$ 1.798,80 por 12 meses). Upgrade mensal → anual a qualquer momento, sem perda do tempo já pago.
- **Implementado (4.1.1-6)**:
  - **`internal/pagamento`** — abstração `Gateway` e cliente `ClienteEfi` da Efí Pay: OAuth `client_credentials` com cache de token e mTLS por certificado PEM (`EFIPAY_CERT_PEM`/`EFIPAY_KEY_PEM`); PIX imediato (`PUT /v2/cob/{txid}`, consulta `GET /v2/cob/{txid}`, cadastro do webhook `PUT /v2/webhook/{chave}`); assinatura recorrente no cartão (plano `POST /v1/plan` com cache por processo e assinatura `one-step` em `POST /v1/plan/{id}/subscription/one-step`; cancelamento `PUT /v1/subscription/{id}/cancel`); resolução das notificações (`GET /v1/notification/{token}`). O backend nunca recebe dados crus de cartão: o `payment_token` é gerado no app/web com a biblioteca JavaScript da Efí (`reuse: true`).
  - **`internal/assinatura`** — ciclo de vida da assinatura e cobrança:
    - `POST /v1/agentes/{id}/assinatura`: contrata assinatura PIX (devolve `pix.copia_e_cola`, `pix.txid`, `pix.expira_em`; expiração de 1 hora) ou cartão recorrente (com `payment_token`, dados do pagador e endereço opcional; aprovado na hora → assinatura já nasce `ativa`). Repetir a contratação com cobrança pendente válida devolve a mesma cobrança (idempotente). Mesmo plano já ativo → `409 assinatura_ja_ativa`; troca mensal → anual vira **upgrade**: crédito proporcional calculado pelo tempo restante (`crédito = preço_mensal × restante / total do ciclo`, arredondado) descontado da cobrança do plano anual; o novo ciclo de 12 meses começa na confirmação do pagamento. Outras trocas → `409 plano_nao_suportado`.
    - `POST /v1/assinaturas/{id}/cancelar`: valida posse, cancela a assinatura recorrente no gateway (cartão), invalida cobranças pendentes (`falhou`), marca `cancelada` e suspende o agente publicado (`agentes.status = suspenso`). Assinatura já cancelada/expirada → `409 assinatura_nao_cancelavel`; de outro usuário/inexistente → `404 assinatura_nao_encontrada`.
    - **Confirmação de pagamento**: PIX pago → `pagamentos.status = pago` (`pago_em` do PIX), `assinatura.status = ativa`, `inicio_em = pago_em` e `fim_em = pago_em + periodicidade` (renovações somam ao `fim_em` vigente quando ainda no futuro). Cartão: a Efí cobra a recorrência e notifica; cobrança local pendente vira `paga` e a assinatura é ativada; cobrança de renovação sem pagamento local gera um `pagamento` tipo `renovacao` e estende o `fim_em`. Pagamento confirmado regulariza o agente que o gating deixou `suspenso` (volta a `publicado`).
    - **Webhook `POST /webhooks/efipay?token=<EFIPAY_WEBHOOK_TOKEN>`**: token do query conferido em tempo constante (`403 webhook_invalido`); aceita o formulário/JSON `notification=<token>` (API Cobranças) ou `{"pix":[{"txid":...}]}` (API Pix); o pagamento é sempre reconfirmado no gateway. Idempotência em `webhook_eventos` com `origem = "efipay"` (`notif:<token>` ou `pix:<txid>`): eventos já processados viram duplicados; eventos sem efeito (PIX ainda não pago, cobrança desconhecida) não retêm a chave e são reavaliados na próxima entrega; em erro interno o evento é removido e a API responde 500 (ou `502 pagamento_gateway_falhou` se o gateway não responder).
    - **`worker` (`cmd/worker`)**: a cada 10 minutos executa `Manutencao` — expira assinaturas ativas com `fim_em` vencido (e suspende o agente publicado) e gera a cobrança PIX de renovação (tipo `renovacao`) das assinaturas PIX que vencem em até 3 dias e ainda não têm cobrança pendente; o cartão é renovado automaticamente pela Efí. A próxima cobrança PIX pendente aparece em `GET /v1/agentes/{id}/assinatura` (`pagamento_pendente`).
  - **Gating**: `agente.Service.Publicar`, `internal/canais` (webhook/widget) e `TemAtiva` consultam a assinatura ativa e vigente (`status = ativa` e `fim_em` no futuro); publicar sem assinatura → `402 assinatura_inativa`; a expiração ou o cancelamento suspende o agente (`suspenso`) e o atendimento fica bloqueado até o pagamento regularizar.
- **A fazer nas próximas fases**: parcelamento/3DS e 2FA do cartão, estorno automático de PIX pago após cancelamento, avisos de renovação por e-mail/push (app Flutter, 4.1.1-7 a 12) e observância das regras de compra in-app das lojas.

### 4.5 App Flutter (`app/`)

- Um único projeto Flutter para **Android, iOS e web**.
- Organização por funcionalidades (`lib/`): `main.dart`, `rotas.dart` (go_router), `tema.dart`; `core/` (modelos da API, `ApiCliente` HTTP com Bearer + refresh em 401 + multipart, `Api` com os endpoints `/v1`, armazenamento de tokens, erros, rótulos); `estado/providers.dart` (Riverpod: sessão, empresa, agentes, catálogo, assinatura, canais); `telas/` (`portao`, `auth`, `empresa`, `painel`, `wizard` com os 9 passos e `comuns`).
- **Implementado (4.1.1-7)** — lado do empresário:
  - **Autenticação e sessão** — cadastro/login/logout; tokens em `shared_preferences`; restauração da sessão com `GET /v1/me`; renovação automática do access token em 401 (`POST /v1/auth/refresh`, rotativo); erros da API exibidos com o envelope `{"erro": {codigo, mensagem, campos}}` (validação por campo nos formulários).
  - **Onboarding e empresa** — sem empresa cadastrada o app abre "Cadastre sua empresa" (nome, segmento CNAE, UF, municípios); edição posterior pelo painel e passo 1 do wizard.
  - **Painel do empresário** — empresa, lista de agentes com status (`rascunho`/`publicado`/`suspenso`), publicar/despublicar, excluir com confirmação, criar novo agente e sair.
  - **Wizard de treinamento (9 passos)** — 1 Negócio; 2 Agente (nome/apresentação); 3 Atendimento (agendamentos, modalidades, agenda, dias e horários com seletor 24h); 4 Vendas (tipos de produto); 5 Catálogo (até 10 itens: preço, duração/unidade, link, ativo); 6 Instruções (regras-limite e manual PDF até 10 MB via `file_picker`/multipart); 7 Contato; 8 Teste (chat com `POST /v1/agentes/{id}/teste`, saudação inicial com preços); 9 Ativar (publicação, assinatura PIX com copia-e-cola e "Atualizar status", upgrade mensal → anual com crédito, cancelamento, canais do widget com chave/snippet e conexão/desconexão Meta pelo link de autorização). Cada passo que altera o agente salva via `PUT /v1/agentes/{id}` (ou endpoints próprios) e atualiza os providers.
  - **Testes** — `flutter analyze` e `flutter test` com servidor falso em memória (`MockClient`) e armazenamento em memória: cadastro → empresa → painel, login/erro, sessão persistida, refresh em 401, wizard completo (regras, catálogo, teste, PIX, publicação, upgrade, cancelamento), validação de regras, criação/exclusão de agente e modelos.
- **Stack**: estado com **Riverpod** 3 (`flutter_riverpod`), navegação com **go_router**, HTTP com `http`, tokens com `shared_preferences`, seleção de PDF com `file_picker`, deep links com `app_links` e Firebase (`firebase_core`, `firebase_messaging`, `firebase_analytics`, `firebase_crashlytics`); UI com `material_ui` (tema escuro). O Firebase é opcional: sem as chaves `FIREBASE_*` (via `--dart-define`) push, analytics e crash reporting ficam desligados e o app funciona normalmente.
- **A fazer nas próximas demandas**: submissão às lojas com fichas, privacidade e políticas (4.1.1-12). O cartão recorrente é contratado pelo site (o `payment_token` é gerado pela biblioteca JS da Efí); no app a contratação é por PIX.
- **Implementado (4.1.1-8) — experiência do cliente**: entrada pela tela de login em "Sou cliente — falar com um agente" (`/cliente`); o cliente cola o link/código do convite (a chave pública de 64 hex do widget, podendo vir dentro de um link ou do snippet) e abre `/cliente/:chave`. A tela do cliente (`telas/cliente/cliente_tela.dart`) carrega a vitrine e mostra abas:
  - **Catálogo** — itens ativos com preço, tipo, duração e link; itens sem duração em minutos/horas aparecem sem o selo "Agendável"; apresentação do agente.
  - **Conversar** — chat com o agente pela API pública do widget (`POST /v1/widget/{chave}/mensagens`), com identificador anônimo do visitante persistido por chave (`contatoClienteProvider`).
  - **Agendar** (quando a agenda está habilitada e há item agendável) — escolha do serviço, das próximas datas em que o agente funciona, dos horários livres de `GET /v1/widget/{chave}/horarios` (atualizados a cada troca de item/data e após agendar), nome e contato; confirmação em `POST /v1/widget/{chave}/agendamentos` com tela de sucesso ("Horário marcado!", item, dia, horário e nome) e opção de novo agendamento. Erros de gating (convite inválido, agente não publicado, assinatura inativa) e de horário ocupado têm mensagens amigáveis; chave desconhecida → "Atendimento não encontrado".
  - **Testes** — `test/cliente_test.dart`: fluxo completo (convite → catálogo → conversa → agendamento → horário ocupado some da lista), convite desconhecido, agente não publicado, agente sem agenda (sem aba Agendar) e API do cliente (vitrine, horários, conflito 409, validações 422, item não agendável e conversa).
- O app fala apenas com a API Go (`/v1`), nunca com o banco nem com o Ollama diretamente. `API_BASE_URL` é definida em tempo de build (`--dart-define=API_BASE_URL=...`, padrão `http://localhost:8080`).

### 4.6 Site institucional e CMS

- **Implementado (4.1.1-14) no repositório do Sistema** (`Marcos-P-S-S-A/sistema`, commit `ac212ec`; não altera o backend Go):
  - **Home ligada ao CMS** — a página inicial do site (Django, `frontend/templates/index.html` + parciais `index/*.html`) passou a ler do registro único `institucional.Pagina` também os textos que estavam fixos nos templates: novos campos `texto_suporte`, `texto_comunidade` e `texto_contato` (migração `0008_pagina_textos_home.py`, que já leva para o banco os textos atuais para nada mudar visualmente), exibidos com `linebreaks` (quebras de linha viram parágrafos) em `empresa.html` e `contato.html`. Os textos já existentes (`empresa`, `resultados`, `autenticidade`, `texto_agendamentos`, `texto_cursos`, `texto_produtos`, `h1_home`, SEO) continuam no CMS e agora também preservam parágrafos; o `PaginaAdmin` ganhou `fieldsets` por seção (Identidade, SEO, Contato e redes, Seções da home, Contato, Agendamentos, Cursos, Produtos, Documentos legais). Os flags `agendamentos`, `cursos` e `produtos` seguem controlando seção + link do menu; "Agendamentos" só aparece com estabelecimento publicado (`status=True`) e com funcionamento cadastrado (novo `tem_agendamentos_publicos` no context processor `pagina_context`).
  - **Links corrigidos** — `index/menu.html`: navegação (Início, Empresa, Agendamentos, Cursos, Produtos, Contato) presente em todas as páginas (não só na home), com âncoras relativas na home e `/#secao` nas páginas internas, e botão do menu mobile sempre renderizado; `home.html` (Minha conta, `/usuario/home/`) deixou de ter um menu próprio com `href="#"` em Cursos/Produtos e um dropdown que dependia de Popper: passou a usar o menu padrão e ganhou atalhos funcionais para Meus agendamentos, Alterar e-mail, Alterar senha e Sair (POST em `logout`); o link "Preferências de cookies" em `privacidade.html` e `cookies.html` deixou de ser `href="#"` e aponta para `/cookies/` (o JS de consentimento continua abrindo o painel de preferências); o botão de finalizar atendimento em `usuario/agendamentos.html` virou `<button type="button">` em vez de `<a href="#">`.
  - **Testes** — `backend/institucional/tests.py` (textos das seções vindos do CMS e parágrafos, textos opcionais vazios, H1/SEO, flags de seções, agendamentos só com estabelecimento publicado e funcionamento, estabelecimento sem status, menu nas páginas internas com âncoras `/#secao`, ausência de `href="#"` e de âncoras sem seção, links internos das páginas públicas respondendo) e `backend/usuario/tests.py` (Minha conta com links funcionais, logout encerrando a sessão, exigência de login): 13 testes novos, 27 no total do Sistema (`python manage.py test`).
  - **Para o deploy**: rodar `python manage.py migrate` no servidor (aplica a `0008` e preenche os textos da home a partir dos atuais). Os pontos restantes são de conteúdo da produção (preencher os campos no admin e republicar), não de código.
- O backend novo não serve o site institucional: apenas a API, webhooks e o widget.

### 4.7 Notificações push e deep links

- **Implementado (4.1.1-9)**:
  - **Backend `internal/push`** — registro de dispositivos (`dispositivos_push`: usuário, token/ID de instalação, plataforma `android`/`ios`/`web`, token único com upsert que transfere o aparelho para o último usuário logado) e envio pelo **Firebase Cloud Messaging HTTP v1**: o `ClienteFCM` lê a conta de serviço do Firebase (JSON), assina um JWT RS256 (`iss`/`scope`/`aud`/`iat`/`exp`) para obter o access token OAuth2 (com cache até expirar) e chama `POST /v1/projects/{project_id}/messages:send` com `notification` (título/corpo) e `data` (ex.: `rota`). Tokens recusados pelo FCM (`404`/`UNREGISTERED`/`INVALID_ARGUMENT`) viram `ErrTokenInvalido` e são removidos do banco; demais falhas são apenas registradas em log (envio best-effort). Sem `FIREBASE_SERVICE_ACCOUNT_JSON`/`FIREBASE_PROJECT_ID` o serviço fica desligado (dispositivos ainda são registrados; nenhum push é enviado) e a API avisa no log.
  - **Rotas** — `POST /v1/dispositivos` (`{token, plataforma}` → `204`; valida token de 10 a 4096 caracteres e plataforma) e `DELETE /v1/dispositivos` (`{token}` → `204`, remove apenas do usuário autenticado; idempotente), ambas autenticadas.
  - **Gatilhos** — **novo agendamento** (`agendamento.Dependencias.AvisarAgendamento`, chamado após gravar o agendamento): notifica o dono do agente com "Novo agendamento — <item> — DD/MM/AAAA às HH:MM (<cliente>)" e `rota = /painel`; **pagamento confirmado** (`assinatura.Dependencias.AvisarAssinatura`, chamado ao ativar/renovar a assinatura): notifica "Pagamento confirmado" com `rota = /painel`. Falha no aviso nunca desfaz o agendamento/pagamento.
  - **App `core/push.dart`** — `ServicoPush` + `ServicoPushFirebase` (`firebase_core`/`firebase_messaging`): inicializa o Firebase com opções de `--dart-define` (`FIREBASE_API_KEY`, `FIREBASE_APP_ID`, `FIREBASE_MESSAGING_SENDER_ID`, `FIREBASE_PROJECT_ID`; `FIREBASE_VAPID_KEY` no web), pede permissão de notificações, registra o aparelho (`register()` + `onRegistered`, API de Firebase Installation ID), escuta mensagens em primeiro plano (`onMessage` → SnackBar com título/corpo), toque/abertura (`onMessageOpenedApp`/`getInitialMessage` → navega para `data.rota`) e envia o token ao backend (`POST /v1/dispositivos`) assim que há sessão autenticada (token recebido antes do login fica pendente e é registrado após entrar). Sem as chaves ou sem permissão o serviço apenas avisa no log e o app segue sem push.
  - **App `core/links_profundos.dart` + `app_links`** — `FonteLinks`/`FonteLinksAppLinks` entregam o link inicial e os links com o app aberto; `rotaDeLink` traduz `theworldbusiness://cliente/<chave>`, `theworldbusiness://convite/<chave>`, `theworldbusiness://painel`, `theworldbusiness://agentes/<id>/wizard` e URLs `https://app.theworldbusiness.com.br/cliente/<chave>` (ou `/convite/<chave>`) para as rotas do go_router; domínios desconhecidos são ignorados; `rotaParaNavegacao` também aceita rotas internas (`/cliente/<chave>`) vindas de push. O link inicial tem prioridade sobre o redirecionamento padrão do portão (login/empresa/painel): um convite abre direto a tela do cliente sem login; um link de agente do empresário abre o wizard (ou cai no login se não houver sessão). No web, `usePathUrlStrategy` (`flutter_web_plugins`, import condicional) produz URLs limpas (`/cliente/<chave>`); `/convite/:chave` é um alias da rota do cliente. No Android, `AndroidManifest.xml` declara `singleTask`, permissões `INTERNET`/`POST_NOTIFICATIONS`, intent filters do esquema `theworldbusiness` e App Links `https` (`autoVerify`, `/cliente` e `/convite`), além do meta-data de registro por Installation ID; no iOS, `Info.plist` declara `CFBundleURLTypes`, `UIBackgroundModes` (`remote-notification`), `FirebaseMessagingInstallationIdEnabled` e desliga o deep linking nativo do Flutter (`FlutterDeepLinkingEnabled=false`) para não tratar o link duas vezes.
  - **Testes** — backend: `internal/push` (registro/upsert/remoção, notificação a vários aparelhos, truncamento, token inválido removido, cliente FCM com servidor falso que valida o JWT RS256/claims e o payload `messages:send`, cache/expiração do token OAuth, validações da conta de serviço), callback de assinatura em `internal/assinatura` e integração PostgreSQL (`POST/DELETE /v1/dispositivos`, isolamento por usuário, push disparado por novo agendamento, remoção automática de token inválido). App: `test/push_links_test.dart` com `FonteLinksFake`/`ServicoPushFake` (links com o app aberto e link inicial para cliente e wizard, domínio desconhecido ignorado, tradução de links, registro do token antes/depois do login sem duplicar, aviso de push em primeiro plano, toque navegando para a rota).
- **A fazer nas próximas fases**: gestão interna dos agendamentos, central de notificações no app, publicação dos arquivos `assetlinks.json`/`apple-app-site-association` e das credenciais Firebase/APNs quando o domínio/host definitivo estiver definido (4.1.1-11/12/13).

### 4.8 Analytics e crash reporting

- **Implementado (4.1.1-10)** — só no app; o backend não muda:
  - **`core/firebase.dart`** — `opcoesFirebase()` monta o `FirebaseOptions` a partir de `--dart-define` (`FIREBASE_API_KEY`, `FIREBASE_APP_ID`, `FIREBASE_MESSAGING_SENDER_ID`, `FIREBASE_PROJECT_ID`; opcionais `FIREBASE_MEASUREMENT_ID` e `FIREBASE_STORAGE_BUCKET`; `FIREBASE_VAPID_KEY` só no web) e `inicializarFirebase()` inicializa o Firebase uma única vez (idempotente, nunca lança; sem as chaves devolve `false` e o app segue sem Firebase). O push (`core/push.dart`) passou a usar o mesmo bootstrap.
  - **`core/telemetria.dart`** — interface `Telemetria` (`iniciar`, `registrarEvento`, `definirTela`, `definirUsuario`, `registrarErro`) e implementação `TelemetriaFirebase` com **Firebase Analytics/GA4** (`logEvent`, `logScreenView`, `setUserId`) e **Crashlytics** (`recordError`, `setUserIdentifier`; a coleta só é ligada quando o Firebase está configurado; o Crashlytics não existe no web e não é chamado lá). Todos os métodos são no-op seguros sem Firebase e nunca lançam. `limparParametros` descarta valores nulos, mantém `num`/`String` e converte o restante em texto.
  - **Eventos** (`Eventos`) — `login`, `sign_up` (cadastro), `logout`, `criar_agente`, `salvar_agente` (com `etapa`), `excluir_agente`, `publicar_agente`/`despublicar_agente` (`origem` `painel`/`ativar`), `salvar_item_catalogo` (`acao` criar/editar), `mensagem_teste`, `iniciar_assinatura` (`plano`, `tipo`), `cancelar_assinatura`, `conectar_meta`, `abrir_cliente` (`origem` `convite`/`direto`), `mensagem_cliente`, `agendar_horario` (`duracao_min`), `deep_link_aberto` (`rota`), `notificacao_aberta` (`rota`) e `erro_app` (fallback de erro no web ou sem Crashlytics).
  - **Telas** — `roteadorProvider` registra `ObservadorRotasTelemetria` no `GoRouter`; cada rota tem `name` (`portao`, `login`, `registro`, `empresa`, `painel`, `wizard`, `cliente_entrada`, `cliente`, `cliente_convite`) e as visualizações (`didPush`/`didPop`/`didReplace`) viram `screen_view`.
  - **Usuário** — a sessão associa o id interno do usuário (`definirUsuario`) ao restaurar, entrar ou cadastrar e limpa no logout (apenas o id, sem e-mail ou nome).
  - **Erros** — `main` liga `configurarCapturaDeErros(telemetriaGlobal)` (`FlutterError.onError` encadeado + `PlatformDispatcher.instance.onError`) e `runZonedGuarded`; erros não tratados vão para o Crashlytics (ou para o evento `erro_app` como fallback).
  - **Testes** — `test/telemetria_test.dart` com `TelemetriaFake` (`test/apoio/telemetria_fake.dart`): login/logout e definição/limpeza do usuário, painel/wizard (salvar agente, publicar/despublicar), cliente via deep link (abertura, mensagem, agendamento), telas registradas, catálogo de eventos (únicos, em snake_case), `limparParametros`, no-op sem Firebase e captura de erros assíncronos; `test/push_links_test.dart` também confere os eventos de deep link e de notificação aberta.
- **A fazer na publicação (4.1.1-13)**: informar `FIREBASE_MEASUREMENT_ID`; no Android, aplicar o plugin Gradle do Crashlytics (com `google-services.json` do projeto Firebase) para relatórios com símbolos; no iOS, enviar os `dSYM`. LGPD: o fluxo de consentimento de rastreamento no app precisa ser exibido antes de ativar a coleta (ver §10).

### 4.9 Conta, privacidade e submissão às lojas

- **Implementado (4.1.1-12)**:
  - **Backend `internal/conta`** — `Service.ExcluirConta(ctx, usuarioID, senha)`: valida a senha atual (argon2id; senha vazia → `422 validacao` campo `senha`, errada → `403 senha_invalida`), lista as assinaturas ativas/pendentes dos agentes do usuário com `gateway_id` (assinatura recorrente no cartão), cancela cada uma no gateway de pagamento (best-effort: falha apenas registrada em log; PIX não tem recorrência no gateway) e exclui o usuário. O `store.Contas` implementa `conta.Repositorio` (`BuscarUsuarioPorID`, `ListarAssinaturasComGatewayDoUsuario`, `ExcluirUsuario`); a exclusão do usuário apaga em cascata empresa, agentes, regras, catálogo, canais, conversas, mensagens, assinaturas, pagamentos, agendamentos, dispositivos de push e refresh tokens. `webhook_eventos` permanece (idempotência, sem vínculo com o usuário). O access token já emitido continua assinado até expirar (15 min), mas o perfil responde `401 token_invalido` e qualquer nova exclusão `404 usuario_nao_encontrado`.
  - **Rota** — `DELETE /v1/me` (autenticada; corpo `{"senha": "..."}` → `204`).
  - **App** — `Api.excluirConta(senha)` (`DELETE /v1/me` + limpeza dos tokens locais), `SessaoController.excluirConta` (encerra a sessão, registra o evento `excluir_conta` e desvincula o usuário na telemetria) e, no painel do empresário, o botão **Excluir minha conta** com diálogo explicativo, campo de senha com erros da API (`senha_invalida`, `validacao`) e confirmação; ao concluir, volta ao login com o aviso "Conta excluída.".
  - **Material de submissão (`app/lojas/`)** — `google-play.md` e `app-store.md` (fichas, palavras-chave, textos promocionais, respostas de Segurança dos Dados/App Privacy, classificação e notas de revisão), `privacidade.md/.html` (Política de Privacidade/LGPD), `termos.md/.html` (Termos de Uso), `exclusao-de-conta.md/.html` (página web de exclusão de conta, exigida pelas lojas) e `README.md` (checklist de submissão, pendências e riscos). Os `.html` são estáticos (tema escuro) prontos para publicar em `theworldbusiness.com.br/privacidade`, `/termos` e `/exclusao-de-conta`.
  - **Testes** — `internal/conta/conta_test.go` (senha vazia/incorreta, cancelamento no gateway, gateway desligado/com falha, conta inexistente, erros de repositório, serviço indisponível), `TestExclusaoDeContaComPostgres` (exclusão em cascata, preservação de outra conta, e-mail liberado, token/login antigos recusados) e `app/test/conta_test.dart` (diálogo, validação local, senha errada, exclusão completa, API e telemetria).
- **Pendente do responsável (fora do código)**: contas de desenvolvedor Google Play e Apple, razão social/CNPJ nos documentos legais, caixas de e-mail, publicação das páginas legais no domínio, ícone definitivo e capturas de tela, plugin Gradle do Crashlytics, consentimento de rastreamento no primeiro uso e submissão/revisão nas lojas. Risco a decidir: assinatura por PIX fora do faturamento das lojas (ver `app/lojas/README.md`).

---

## 5. Estrutura do repositório

**Estratégia: monorepo.** Um único repositório Git — `theworldbusiness` (sugestão de remoto: `https://github.com/Marcos-P-S-S-A/theworldbusiness`) — com backend, app, deploy e documentação versionados juntos. Vantagens para operação de uma pessoa: uma PR coordena mudança de contrato da API e do app; um único pipeline; uma única numeração de versões. O código-fonte do novo sistema fica em `SISTEMAS/theworldbusiness/Plataforma/theworldbusiness` no disco.

```
theworldbusiness/
├── README.md
├── docs/
│   └── arquitetura.md            # este documento
├── backend/                      # API Go (um módulo)
│   ├── go.mod
│   ├── .env.example
│   ├── Dockerfile
│   ├── .dockerignore
│   ├── cmd/
│   │   ├── api/                  # servidor HTTP
│   │   ├── worker/               # jobs assíncronos
│   │   └── migrate/              # aplica as migrações e encerra
│   ├── internal/
│   │   ├── config/               # configuração por variáveis de ambiente
│   │   ├── database/             # runner de migrações (schema_migrations)
│   │   ├── httpapi/              # roteador, middlewares, handlers
│   │   ├── apperr/               # erros de aplicação (status, código, campos)
│   │   ├── uid/                  # UUID v4
│   │   ├── auth/                 # cadastro, login, tokens, senhas
│   │   ├── empresa/              # empresa, segmento CNAE, área
│   │   ├── agente/               # agente, persona, regras, manual PDF
│   │   ├── catalogo/             # itens, nome normalizado, limite de 10
│   │   ├── conversa/             # conversas, mensagens, histórico (40 turnos)
│   │   ├── motor/                # orquestração, respondedor LLM e determinístico
│   │   ├── llm/                  # cliente HTTP do Ollama (LLM local)
│   │   ├── pdftext/              # extração de texto do manual PDF
│   │   ├── meta/                 # cliente da Graph API (OAuth, contas, webhook, envio)
│   │   ├── canais/               # canais do agente: Meta, widget do site, cifra, state
│   │   ├── pagamento/            # gateway Efí Pay (PIX, cartão recorrente, notificações)
│   │   ├── agendamento/          # vitrine pública do cliente, horários e agendamentos
│   │   ├── push/                 # dispositivos e notificações push (FCM HTTP v1)
│   │   ├── assinatura/           # planos, assinaturas, cobrança recorrente, gating
│   │   └── store/                # persistência PostgreSQL (pgx/v5)
│   └── migrations/               # migrações SQL versionadas (//go:embed)
├── app/                          # app Flutter (Android, iOS, web)
├── deploy/
│   ├── docker-compose.yml        # db + migrate + api + worker no servidor próprio
│   ├── README.md                 # deploy, segredos no GitHub e rollback
│   └── .env.example
└── .github/
    └── workflows/
        ├── backend.yml           # testes (PostgreSQL), imagem GHCR e deploy SSH (Go)
        └── app.yml               # analyze, testes e builds web/APK (Flutter)
```

Implementado na demanda 4.1.1-3: `config`, `database`, `httpapi`, `apperr`, `uid`, `auth`, `empresa`, `agente`, `catalogo`, `conversa`, `motor` (determinístico), `assinatura`, `store`, `cmd/migrate`, `migrations/` (com testes unitários e de integração com PostgreSQL). Implementado na demanda 4.1.1-4: `llm`, `pdftext` e, em `motor`, o prompt (`prompt.go`) e o respondedor `LLM` com fallback determinístico. Implementado na demanda 4.1.1-5: `meta` (cliente da Graph API e leitura/assinatura de webhook) e `canais` (OAuth, webhook idempotente, credenciais cifradas, widget e `widget_script.go`), com migração `0003_widget_chaves.sql`. Implementado na demanda 4.1.1-6: `pagamento` (cliente Efí Pay para PIX, cartão recorrente e notificações) e, em `assinatura`, a cobrança recorrente (contratação, upgrade, cancelamento, webhook idempotente e manutenção do worker) com o gating de suspensão do agente. Implementado na demanda 4.1.1-7: o app Flutter do empresário em `app/lib` (`core`, `estado`, `telas/auth`, `telas/empresa`, `telas/painel`, `telas/wizard`) com testes em `app/test`. Implementado na demanda 4.1.1-8: `internal/agendamento` (vitrine pública, horários e agendamento do cliente), migração `0004_agendamentos.sql`, rotas públicas do widget e a área do cliente no app (`telas/cliente/`). Implementado na demanda 4.1.1-9: `internal/push` (registro de dispositivos e envio pelo FCM HTTP v1), migração `0005_dispositivos_push.sql`, rotas `/v1/dispositivos` e, no app, `core/push.dart` (Firebase Messaging), `core/links_profundos.dart` (app_links + go_router, URL strategy no web) e os ajustes de Android/iOS para deep links e push. Implementado na demanda 4.1.1-10: `core/firebase.dart` (bootstrap único do Firebase via `--dart-define`), `core/telemetria.dart` (Firebase Analytics/GA4 + Crashlytics, observador de rotas e captura global de erros) e a instrumentação dos eventos de negócio no app. Implementado na demanda 4.1.1-11: assinatura de release Android (`android/key.properties` ou variáveis `ANDROID_KEYSTORE_*`), workflow `release.yml` (AAB/APK, IPA e envio à faixa interna do Google Play/TestFlight) e `app.yml` validando `flutter build appbundle --release`. Implementado na demanda 4.1.1-12: `internal/conta` + `store.Contas` + rota `DELETE /v1/me` (exclusão da conta com senha, cancelamento de assinaturas recorrentes no gateway e remoção em cascata), diálogo "Excluir minha conta" no painel do app (evento `excluir_conta`) e material de submissão às lojas em `app/lojas/` (fichas, privacidade, termos, exclusão de conta e checklist). Implementado na demanda 4.1.1-13 no repositório do Sistema (`Marcos-P-S-S-A/sistema`, commit `0947885`): comando `python manage.py carregar_base <arquivo.json>` (`backend/negocio/carregador_base.py` + `management/commands/carregar_base.py`) que valida tudo antes de gravar e faz upsert idempotente, em transação, de serviços (chave `codigo`), empresas (chave `cnpj`), divisões percentuais (percentual da empresa + da plataforma = 100.00, com serviços) e estabelecimentos (chave `endereco`, com `Funcionamento_Estabelecimento`; padrão seg–sex 09:00–18:00 e sáb 09:00–13:00 quando o bloco é omitido, com aviso), além de `--dry-run`, leitura por stdin (`-`), modelo em `deploy/base_producao.exemplo.json`, guia em `BASE_PRODUCAO.md` e 14 testes (`manage.py test negocio`). Entra na demanda seguinte: home no CMS e links mortos (4.1.1-14, site institucional).

---

## 6. Modelo de dados (PostgreSQL 16)

Todas as tabelas de domínio carregam `id` (UUID) e `criado_em`/`atualizado_em` (quando aplicável); o isolamento por empresa é feito por `empresa_id` em cada consulta. O schema real está em `backend/migrations/0001_init.sql` (+ `0002_seed_planos.sql`, `0003_widget_chaves.sql`, que preenche a chave pública dos canais `widget` de agentes criados antes da 4.1.1-5, `0004_agendamentos.sql`, tabela `agendamentos` da agenda do cliente, e `0005_dispositivos_push.sql`, tabela `dispositivos_push` das notificações), fiel aos passos do wizard de atendimento.

| Tabela | Campos principais | Observações |
|---|---|---|
| `usuarios` | `email` (único), `senha_hash`, `nome`, `papel` | `papel`: `empresario` / `admin`; `senha_hash` em argon2id (PHC) |
| `auth_refresh_tokens` | `usuario_id`, `token_hash`, `expira_em`, `revogado_em` | Refresh opaco de 30 dias, guardado só como SHA-256, rotativo |
| `empresas` | `usuario_id` (único), `nome`, `segmento_cnae`, `estado`, `municipios` | Uma por usuário; CNAE com 7 dígitos ou `dddd-d/dd`; UF válida; municípios exigem estado |
| `agentes` | `empresa_id`, `nome`, `apresentacao`, `nome_responsavel`, `whatsapp_responsavel`, `whatsapp_transferencia`, `manual_pdf`, `manual_pdf_nome`, `status` | Passos 2, 7 e manual do passo 6; `status`: `rascunho`, `publicado`, `suspenso`; PDF até 10 MB (magic `%PDF-`). Ao criar, o agente ganha um canal `widget` `conectado` |
| `agente_regras` | `agente_id` (único), `realiza_agendamentos`, `modalidades`, `gerencia_agenda`, `dias_funcionamento`, `horarios_por_dia`, `vende_produtos`, `tipos_produto`, `regras_limite` | Passos 3, 4 e 6. `modalidades`: `local_atendimento`, `atendimentos_online`, `vai_ate_cliente`; `dias_funcionamento`: 0 = segunda … 6 = domingo; `horarios_por_dia` JSONB `{dia: {abertura, fechamento, intervalo_inicio, intervalo_fim}}` (HH:MM 24h, intervalo dentro do horário); `tipos_produto`: `produto_fisico`, `produto_virtual`, `imovel`. Níveis dependentes são limpos quando o nível superior está desligado |
| `catalogo_itens` | `agente_id`, `nome`, `nome_normalizado`, `tipo`, `preco_centavos`, `duracao`, `duracao_unidade`, `link`, `ativo` | Passo 5: 0–10 itens por agente; `tipo`: `servico`, `produto_fisico`, `produto_virtual`, `imovel`; nome normalizado (minúsculas, sem acentos) único por agente; duração > 0 obrigatória para `servico` e `produto_virtual` (virtual só em `dia`); compatível com as regras do agente |
| `canais` | `agente_id`, `tipo`, `status`, `identificador_externo`, `credenciais_cifradas` | `tipo`: `whatsapp`, `messenger`, `instagram`, `widget`; `status`: `desconectado`, `conectado`, `erro`; `identificador_externo` é o id da página/conta IG/`phone_number_id` ou, no `widget`, a chave pública de 64 hex; `credenciais_cifradas` guarda `{token, nome}` em AES-256-GCM; índice único parcial em `(tipo, identificador_externo)` quando preenchido |
| `conversas` | `agente_id`, `canal_id`, `contato_externo` | Uma conversa por contato e canal (chave única) |
| `mensagens` | `conversa_id`, `direcao`, `conteudo`, `status_envio` | `direcao`: `entrada`/`saida`; `status_envio`: `recebida`, `pendente`, `enviada`, `entregue`, `erro`; histórico lido em janela de 40 turnos |
| `planos` | `codigo` (`mensal`/`anual`), `preco_centavos`, `periodicidade_meses` | Seed: `mensal` 19990/1 (R$ 199,90/mês) e `anual` 179880/12 (R$ 149,90/mês, pago pelo ano inteiro) |
| `assinaturas` | `agente_id`, `plano`, `status`, `inicio_em`, `fim_em`, `gateway_id` | `status`: `pendente`, `ativa`, `expirada`, `cancelada`; ativa e dentro do prazo libera a publicação; `gateway_id` guarda a assinatura recorrente no cartão (`subscription_id` da Efí; vazio no PIX) |
| `pagamentos` | `assinatura_id`, `gateway`, `gateway_id`, `tipo`, `valor_centavos`, `status`, `pago_em`, `payload` | Espelho idempotente do gateway (`gateway`, `gateway_id` únicos); `tipo`: `assinatura` (primeira cobrança), `renovacao` ou `upgrade`; `status`: `pendente`, `pago`, `falhou`, `estornado`; `payload` (JSONB) guarda `forma_pagamento` (`pix`/`cartao`), `plano`, `credito_centavos`, `txid`, `copia_e_cola`, `expira_em`, `assinatura_gateway_id` e `motivo` |
| `webhook_eventos` | `origem`, `chave`, `payload`, `processado_em` | Idempotência (`origem`, `chave` únicos) |
| `agendamentos` | `agente_id`, `item_id`, `item_nome`, `cliente_nome`, `cliente_contato`, `data`, `hora_inicio`, `hora_fim`, `status`, `observacao` | Agenda marcada pelo cliente no widget/app; `item_id` fica nulo se o item for excluído (`item_nome` guarda o nome no momento); `status`: `confirmado`, `cancelado`, `concluido`; índice único parcial `(agente_id, data, hora_inicio)` para `status = 'confirmado'` evita marcação dupla |
| `dispositivos_push` | `usuario_id`, `token`, `plataforma`, `criado_em`, `atualizado_em` | Aparelho/navegador para notificações push; `plataforma`: `android`, `ios`, `web`; `token` único (upsert transfere o aparelho para o último usuário logado); tokens recusados pelo FCM são removidos |

O runner de migrações mantém também `schema_migrations (versao, aplicada_em)`.

Regras de integridade relevantes: um item de catálogo pertence a um agente; um canal externo (ex.: página do Facebook, número do WhatsApp) não pode estar conectado a mais de um agente; a assinatura ativa é condição para `agentes.status = publicado` (verificada pela API antes de publicar).

---

## 7. Superfície da API (v1)

Autenticados com `Authorization: Bearer <access token>`; JSON em UTF-8. Legenda: **[feito]** já implementado (demandas 4.1.1-3 em diante); **[4.1.1-x]** entra na demanda indicada.

**Públicos**
- `GET /healthz` (vivo) e `GET /readyz` (ping no PostgreSQL) **[feito]**
- `GET /v1/planos` (planos mensal e anual) **[feito]**
- `GET /webhooks/meta` (verificação `hub.mode`/`hub.verify_token`/`hub.challenge`) e `POST /webhooks/meta` (eventos; assinatura `X-Hub-Signature-256` e idempotência) **[feito]**
- `POST /webhooks/efipay?token=<EFIPAY_WEBHOOK_TOKEN>` (notificações da Efí: `notification=<token>` ou `{"pix":[{"txid":...}]}`; pagamento reconfirmado no gateway e idempotência em `webhook_eventos`) **[feito]**
- `GET /widget.js` e `POST /v1/widget/{chave}/mensagens` (widget do site: `{"mensagem": "...", "contato": "..."}` → `{"resposta": "...", "conversa_id": "..."}`) **[feito]**
- `GET /v1/widget/{chave}` (vitrine do cliente: agente, empresa, catálogo ativo, agenda habilitada/dias/horários), `GET /v1/widget/{chave}/horarios?item_id=&data=AAAA-MM-DD` (horários livres do item na data) e `POST /v1/widget/{chave}/agendamentos` (`{item_id, data, hora_inicio, cliente_nome, cliente_contato, observacao?}` → `201` agendamento; `409 horario_indisponivel`; `422 validacao`) **[feito]**

**Autenticação**
- `POST /v1/auth/registro`, `POST /v1/auth/login`, `POST /v1/auth/refresh`, `POST /v1/auth/logout` **[feito]**
- `GET /v1/me` **[feito]**
- `DELETE /v1/me` (`{"senha": "..."}` → `204`; confirma a senha, cancela assinaturas recorrentes no gateway e apaga a conta e os dados vinculados; `403 senha_invalida`, `422 validacao` campo `senha`, `404 usuario_nao_encontrado`) **[feito]**

**Empresa e agentes**
- `GET /v1/empresa`, `PUT /v1/empresa` **[feito]**
- `GET/POST /v1/agentes`; `GET/PUT/DELETE /v1/agentes/{id}` **[feito]**
- `POST /v1/agentes/{id}/teste` — chat simulado do wizard (teste do agente; resposta `{"resposta": "..."}`) **[feito]**
- `PUT /v1/agentes/{id}/manual` (multipart, campo `arquivo`, PDF até 10 MB), `DELETE /v1/agentes/{id}/manual` **[feito]**
- `POST /v1/agentes/{id}/publicar` (exige assinatura ativa; sem ela, `402 assinatura_inativa`), `POST /v1/agentes/{id}/despublicar` **[feito]**

**Catálogo**
- `GET/POST /v1/agentes/{id}/catalogo` (máx. 10 itens); `PUT/DELETE /v1/catalogo/{itemId}` **[feito]**

**Canais**
- `GET /v1/agentes/{id}/canais` (canais do agente, sem credenciais); `POST /v1/agentes/{id}/canais/meta` (inicia o OAuth: devolve `{"url": ...}`; sem assinatura ativa → `402 assinatura_inativa`; sem credenciais Meta → `503 meta_nao_configurada`); `DELETE /v1/canais/{canalId}` (canal `widget` → `409 canal_widget_protegido`; de outro dono/inexistente → `404 canal_nao_encontrado`) **[feito]**
- `GET /v1/canais/meta/callback?code=...&state=...` (retorno do OAuth: valida o state assinado, troca o code, descobre e inscreve os canais; devolve `{"agente_id": "...", "canais": [...]}`; state inválido → `400 state_invalido`, `error=access_denied` → `400 oauth_negado`, conflito → `409 canal_em_uso`) **[feito]**

**Assinatura**
- `GET /v1/planos` **[feito]**; `GET /v1/agentes/{id}/assinatura` (mais recente do agente, com `pagamento_pendente` quando houver cobrança PIX/cartão em aberto) **[feito]**
- `POST /v1/agentes/{id}/assinatura` — corpo `{"plano": "mensal"|"anual", "forma_pagamento": "pix"|"cartao", "payment_token"?, "cliente"?: {nome, cpf, email, telefone, nascimento}, "endereco"?: {rua, numero, bairro, cep, cidade, estado}}`; devolve `{"assinatura", "pagamento", "pix"?: {txid, copia_e_cola, expira_em}}`; cria assinatura, gera a cobrança PIX ou a assinatura recorrente no cartão e trata upgrade mensal → anual com crédito (`201`; `409 assinatura_ja_ativa`/`plano_nao_suportado`; `422 validacao`; `503 pagamento_nao_configurado`; `502 pagamento_gateway_falhou`) **[feito]**
- `POST /v1/assinaturas/{id}/cancelar` — cancela a assinatura (e a recorrência no cartão), invalida cobranças pendentes e suspende o agente publicado (`200`; `404 assinatura_nao_encontrada`; `409 assinatura_nao_cancelavel`) **[feito]**

**Notificações push**
- `POST /v1/dispositivos` (`{token, plataforma: "android"|"ios"|"web"}` → `204`; registra/atualiza o aparelho do usuário logado) e `DELETE /v1/dispositivos` (`{token}` → `204`; remove o aparelho do usuário logado) **[feito]**

**Administração (interno)**
- `GET /v1/admin/...` — métricas e suporte (evolução posterior)

---

## 8. Fluxos principais

**A. Treinar, assinar e publicar o agente**
1. Cadastro/login no app → cadastro da empresa (segmento CNAE, estado, municípios).
2. Wizard de 9 passos: Negócio → Agente (nome, apresentação) → Atendimento (`realiza_agendamentos`, modalidades `local_atendimento`/`atendimentos_online`/`vai_ate_cliente`, `gerencia_agenda` com dias 0–6 e horário por dia com intervalo) → Vendas (`vende_produtos`, tipos `produto_fisico`/`produto_virtual`/`imovel`) → Catálogo (0–10 itens por agente: tipo, preço, duração e unidade, link) → Instruções (`regras_limite` + manual PDF até 10 MB) → Contato (responsável, WhatsApp do responsável e de transferência) → Teste (chat embutido) → Canais/Ativar.
3. Escolha do plano (mensal/anual) → cobrança Efí Pay (ou compra in-app no app) → webhook confirma → `assinatura.status = ativa` (ativação via Efí Pay entra na 4.1.1-6; na 4.1.1-3 a API já valida a assinatura ativa).
4. `POST /publicar`: a API revalida os dados obrigatórios e o gating de assinatura; com assinatura ativa o agente passa a `publicado` e responde nos canais conectados e no widget (ao criar, o agente já nasce com o canal `widget` `conectado` e sua chave pública; os canais Meta são conectados pelo OAuth oficial em `POST /v1/agentes/{id}/canais/meta`, implementado na 4.1.1-5).

**B. Mensagem recebida → resposta**
1. Webhook da Meta (ou chamada do widget) chega à API.
2. Valida assinatura/origem; registra em `webhook_eventos` (idempotência por id do evento/mensagem — repetição é ignorada).
3. Resolve canal → agente → verifica assinatura ativa (gating).
4. Carrega histórico recente (até 40 turnos) e monta o contexto: persona, regras, catálogo relevante, instruções e manual.
5. Motor chama o LLM local via Ollama (ou o fallback determinístico em falha/ausência).
6. Persiste a mensagem de saída e envia pela Graph API de forma síncrona no processamento do webhook (status `pendente` → `enviada` ou `erro`; a retentativa assíncrona das respostas `erro`/`pendente` entra com o worker) ou devolve ao widget.

**C. Cobrança recorrente e gating**
1. `POST /v1/agentes/{id}/assinatura` cria a assinatura (`pendente`) e a cobrança no gateway: PIX com copia-e-cola (expira em 1 hora) ou cartão recorrente com `payment_token` (aprovado na hora → assinatura já `ativa`). Repetir com cobrança pendente válida devolve a mesma cobrança.
2. No PIX, a Efí notifica `POST /webhooks/efipay?token=...` quando o pagamento é confirmado; no cartão, a Efí cobra a recorrência e notifica cada cobrança. A API reconfirma no gateway, marca `pagamentos.pago`, ativa/renova a assinatura e regulariza o agente `suspenso` (volta a `publicado`).
3. O `worker` (a cada 10 minutos) expira assinaturas vencidas — suspende o agente publicado pelo gating — e gera a cobrança PIX de renovação das assinaturas que vencem em até 3 dias (o cartão é renovado automaticamente pela Efí). A cobrança PIX pendente aparece em `GET /v1/agentes/{id}/assinatura` (`pagamento_pendente`).
4. Upgrade de plano (mensal → anual): crédito proporcional pelo tempo restante descontado da primeira cobrança do plano anual; o novo ciclo de 12 meses começa na confirmação do pagamento e a assinatura recorrente antiga do cartão é cancelada.
5. Cancelamento: encerra a recorrência no gateway (quando houver), invalida cobranças pendentes, marca `cancelada` e suspende o agente publicado.

---

## 9. Ambientes, deploy e operação

| Ambiente | Como roda |
|---|---|
| Desenvolvimento local | PostgreSQL 16 via `deploy/docker-compose.yml` (serviço `db`, publicado em `127.0.0.1:5433` no host para não conflitar com o PostgreSQL do Sistema na 5432); `go run ./cmd/migrate` aplica as migrações; `go run ./cmd/api` e `go run ./cmd/worker`; app: `flutter run`. |
| Produção | Servidor próprio (Ubuntu 24.04 LTS, Docker + Compose) compartilhado com o Sistema; imagem do backend publicada no GHCR (`ghcr.io/marcos-p-s-s-a/theworldbusiness-backend`); `migrate` roda até concluir (`service_completed_successfully`) antes de `api` e `worker`; `api` em `127.0.0.1:8081` atrás do Nginx; Cloudflare na frente; `worker` sem porta; `db` PostgreSQL 16 com volume próprio e `pg_dump` diário. |

- **Domínio sugerido**: `api.theworldbusiness.com.br` (a confirmar) — o site institucional permanece em `www.theworldbusiness.com.br`.
- **Efí Pay**: criar a aplicação na conta Efí (credenciais `Client-Id`/`Client-Secret`, chave PIX e certificado mTLS em PEM em `deploy/certs/`, montado em `/certs` no `api` e no `worker`), definir `EFIPAY_AMBIENTE=producao` e `EFIPAY_WEBHOOK_TOKEN` (usado na URL `https://<API_PUBLIC_URL>/webhooks/efipay?token=...`, enviada como `notification_url` das assinaturas e cadastrada como webhook PIX). Passo a passo em `deploy/README.md`. Sem credenciais, `api` e `worker` sobem avisando no log e a contratação/webhook respondem `503 pagamento_nao_configurado`.
- **Meta**: cadastrar no painel da Meta o webhook `https://<API_PUBLIC_URL>/webhooks/meta` (verify token = `META_WEBHOOK_VERIFY_TOKEN`; campos `messages` e `messaging_postbacks`) e o redirect URI do OAuth `https://<API_PUBLIC_URL>/v1/canais/meta/callback`; preencher `META_APP_ID`, `META_APP_SECRET` e `TOKEN_ENCRYPTION_KEY` (`openssl rand -hex 32`) em `deploy/.env`. Passo a passo em `deploy/README.md`.
- **Ollama**: já instalado no servidor; o container acessa pelo host via `OLLAMA_URL=http://host.docker.internal:11434` (com `host-gateway` no Compose). Definir `OLLAMA_MODEL` (ex.: `llama3.1:8b`) liga o LLM no motor; vazio = respondedor determinístico. A aquisição/uso da RTX 3060 12 GB no atendimento é a última demanda.
- **Backups e monitoramento**: `pg_dump` diário com retenção externa; logs JSON no `stdout` coletados pelo Docker; `/healthz` e `/readyz` para monitoramento.

| Variável | Uso | Onde |
|---|---|---|
| `APP_ENV` | `development` / `production` | api, worker |
| `HTTP_ADDR` | endereço de escuta da API (padrão `:8080`) | api |
| `DATABASE_URL` | conexão PostgreSQL (padrão local `localhost:5433`; definida no Compose como `db:5432`) | migrate, api, worker |
| `DB_NAME`, `DB_USER`, `DB_PASSWORD` | credenciais do banco no Compose | deploy |
| `OLLAMA_URL`, `OLLAMA_MODEL` | LLM local (Ollama): URL e modelo; `OLLAMA_MODEL` vazio = só respondedor determinístico | api, worker |
| `JWT_SECRET` | assinatura dos JWT (obrigatório em produção; efêmero em desenvolvimento se ausente) | api, worker |
| `API_PUBLIC_URL` | URL pública da API, sem barra final (padrão `http://localhost:8080`); usada no redirect URI do OAuth Meta: `API_PUBLIC_URL + /v1/canais/meta/callback` | api |
| `TOKEN_ENCRYPTION_KEY` | cifra das credenciais dos canais (AES-256-GCM; 64 hex, base64 de 32 bytes ou 32 bytes; obrigatória em produção; em desenvolvimento, vazia, usa a chave fixa de desenvolvimento) | api, worker |
| `META_APP_ID`, `META_APP_SECRET` | app da Meta para OAuth, envio pela Graph API e verificação da assinatura do webhook (vazios → `503 meta_nao_configurada`) | api, worker |
| `META_WEBHOOK_VERIFY_TOKEN` | verify token da verificação `GET /webhooks/meta` (vazio → `403 verificacao_invalida`) | api |
| `META_GRAPH_VERSION`, `META_GRAPH_URL`, `META_OAUTH_URL` | opcionais: versão da Graph API (`v21.0`) e URLs (`https://graph.facebook.com`, `https://www.facebook.com`) | api, worker |
| `EFIPAY_CLIENT_ID`, `EFIPAY_CLIENT_SECRET` | aplicação Efí Pay (OAuth `client_credentials`) para PIX, assinaturas no cartão e notificações (vazios → `503 pagamento_nao_configurado`) | api, worker |
| `EFIPAY_AMBIENTE` | `homologacao` (padrão) ou `producao` — define as URLs das APIs Efí | api, worker |
| `EFIPAY_PIX_CHAVE` | chave PIX que recebe as cobranças (usada em `PUT /v2/cob/{txid}` e no cadastro do webhook PIX) | api, worker |
| `EFIPAY_WEBHOOK_TOKEN` | segredo do webhook: a Efí chama `API_PUBLIC_URL/webhooks/efipay?token=<EFIPAY_WEBHOOK_TOKEN>`; sem ele o webhook recusa (`403 webhook_invalido`) | api, worker |
| `EFIPAY_CERT_PEM`, `EFIPAY_KEY_PEM` | caminhos do certificado e da chave PEM para mTLS da Efí (no Compose, `/certs/...` a partir de `deploy/certs/`) | api, worker |
| `FIREBASE_SERVICE_ACCOUNT_JSON`, `FIREBASE_PROJECT_ID` | conta de serviço e projeto do Firebase para envio de push pelo FCM HTTP v1 (ex.: `/certs/firebase-sa.json`); vazios → push desligado (dispositivos ainda são registrados) | api, worker |
| `FCM_API_URL` | opcional: URL da API FCM (padrão `https://fcm.googleapis.com`; usado em testes/staging) | api, worker |
| `FRONTEND_URL` | CORS e links do app web | api |

---

## 10. Segurança e privacidade (LGPD)

- HTTPS obrigatório (Nginx + Cloudflare); cabeçalhos de segurança; CORS restrito a `FRONTEND_URL` nas rotas do app e `Access-Control-Allow-Origin: *` apenas no widget público (`/widget.js` e `/v1/widget/*`, autenticado pela chave do agente).
- Senhas com argon2id; tokens de acesso curtos; refresh rotativo revogável; rate limit em login e webhooks.
- Segredos somente em variáveis de ambiente; tokens de canais cifrados em repouso; logs sem conteúdo sensível de conversas.
- Webhooks validados por assinatura (`X-Hub-Signature-256` na Meta; validação do Efí Pay) e protegidos por idempotência.
- LGPD: consentimento de cookies no site e de rastreamento no app antes de pixels/SDKs; política de privacidade e termos de uso; identificação clara de que o atendimento é automatizado (bot) nos canais Meta e base legal do atendimento; minimização e retenção definida para conversas; Data Safety (Google Play) e Privacy Labels (App Store). A exclusão da conta é feita pelo próprio app (Painel → Excluir minha conta → `DELETE /v1/me`, com senha) e descrita em `app/lojas/exclusao-de-conta.html`; a Política de Privacidade e os Termos de Uso ficam em `app/lojas/privacidade.html` e `termos.html` (publicar em `theworldbusiness.com.br/privacidade`, `/termos` e `/exclusao-de-conta`). Na telemetria do app (4.1.1-10) a coleta só é ligada quando o Firebase está configurado e usa apenas o id interno do usuário (sem nome nem e-mail); antes de publicar nas lojas o app precisa exibir o consentimento de rastreamento e só então ativar a coleta.

---

## 11. CI/CD

- **`backend.yml`** (GitHub Actions): em push/PR que toquem `backend/**`, `deploy/**` ou o próprio workflow (e manualmente via `workflow_dispatch`):
  - `test` — serviço `postgres:16` efêmero (`theworldbusiness_test`), `gofmt`, `go vet`, `go test ./... -count=1` (unitários + `TestAPIComPostgres` com `TEST_DATABASE_URL`) e `go build ./...` na versão do `go.mod`.
  - `imagem` — build multi-stage do `backend/Dockerfile` (binários `api`, `worker` e `migrate`) com cache do Buildx; em `main` e tags `v*` publica no GHCR `ghcr.io/marcos-p-s-s-a/theworldbusiness-backend` com tags `sha-<7>`, `latest` (branch padrão) e semver (`X.Y.Z`, `X.Y`). Em PR só valida o build (sem push).
  - `deploy` — só em push na `main`, após `imagem`: entra por SSH no servidor (`DEPLOY_HOST`, `DEPLOY_USER`, `DEPLOY_SSH_KEY`, `DEPLOY_PATH`, `DEPLOY_PORT`), atualiza o clone (`git fetch/reset`), roda `docker compose pull` + `up -d` com `IMAGE_TAG=sha-<7>` (o `migrate` conclui antes de `api`/`worker`) e remove imagens antigas. Sem os segredos configurados, apenas registra um aviso e não falha. Instruções em `deploy/README.md`.
- **`app.yml`** (GitHub Actions): em push/PR que toquem `app/**` — Java 21 + Flutter estável (AGP 9.3/Gradle 9.5), `flutter pub get`, `flutter analyze`, `flutter test`, `flutter build web --release`, `flutter build apk --debug` e `flutter build appbundle --release` (valida o build de release; sem segredos o AAB sai assinado em debug; o lint vital do release, que exige JDK 21 e roda também nos plugins, fica desligado no `android/build.gradle.kts`), com artefatos `app-builds` (web + APK debug + AAB) por 14 dias.
- **`release.yml`** (GitHub Actions, *Release (TestFlight e Google Play)* — 4.1.1-11): em tags `v*` e `workflow_dispatch` — job `android` (ubuntu, Java 21): configura a assinatura a partir de `ANDROID_KEYSTORE_BASE64`/`ANDROID_KEYSTORE_PASSWORD`/`ANDROID_KEY_ALIAS`/`ANDROID_KEY_PASSWORD` (ou segue com a chave de debug, avisando), compila `flutter build appbundle --release` e `flutter build apk --release` com `--build-name`/`--build-number` e `--dart-define` (`API_BASE_URL` + `FIREBASE_*` de *Variables*), publica os artefatos por 30 dias e, com `GOOGLE_PLAY_SERVICE_ACCOUNT_JSON`, envia o AAB à faixa `internal` (`r0adkll/upload-google-play`). Job `ios` (macos-latest): sem segredos, compila `flutter build ios --release --no-codesign` e publica `Runner.app`; com `IOS_CERTIFICATE_BASE64`/`IOS_CERTIFICATE_PASSWORD`/`IOS_PROVISIONING_PROFILE_BASE64`/`IOS_TEAM_ID`, instala certificado e perfil num keychain temporário, roda `flutter build ios --config-only` + `xcodebuild archive`/`-exportArchive` (assinatura manual, `app-store-connect`) e envia o IPA ao TestFlight com `fastlane pilot` usando `APPSTORE_KEY_ID`/`APPSTORE_ISSUER_ID`/`APPSTORE_PRIVATE_KEY` (sem estas chaves, só gera o IPA como artefato). Nenhum envio falha por ausência de credenciais.

---

## 12. Rastreabilidade com as demandas (4.1.1 Plataforma)

| Demanda | Entrega nesta arquitetura |
|---|---|
| 1. Arquitetura e estrutura dos repositórios | Este documento; monorepo `theworldbusiness` com `backend/`, `app/`, `deploy/`, `docs/`; esqueleto do backend Go compilando. |
| 2. CI/CD | `backend.yml` (testes com PostgreSQL de serviço, imagem GHCR, deploy SSH/Compose), `app.yml` (analyze, testes, builds web + APK), `backend/Dockerfile`, `deploy/docker-compose.yml` e `deploy/README.md`. |
| 3. API Go | **Implementado (4.1.1-3)**: `internal/auth` (argon2id, JWT HS256, refresh rotativo), `empresa`, `agente` (regras do wizard, manual PDF), `catalogo` (nome normalizado, limite de 10), `conversa` (janela de 40 turnos), `assinatura` (planos + consulta + gating), `motor` (determinístico), `store` (pgx/v5), migrações embutidas (`0001_init`, `0002_seed_planos`), `cmd/migrate`, rotas `/v1` e testes unitários + integração com PostgreSQL. |
| 4. Motor com LLM local via Ollama | **Implementado (4.1.1-4)**: `internal/llm` (cliente HTTP do Ollama com timeout/retentativa), `internal/pdftext` (texto do manual PDF), `internal/motor` (prompt com persona/regras/catálogo/manual/histórico, respondedor `LLM`, validação de preços e links e fallback determinístico) e testes (servidor Ollama falso + integração PostgreSQL). |
| 5. Integrações Meta em Go | **Implementado (4.1.1-5)**: `internal/meta` (cliente da Graph API: OAuth, troca de tokens, descoberta de páginas/Instagram/WhatsApp, inscrição de webhook, envio de mensagens, verificação `X-Hub-Signature-256` e interpretação do payload), `internal/canais` (OAuth com state assinado, credenciais em AES-256-GCM com `TOKEN_ENCRYPTION_KEY`, webhook idempotente por `webhook_eventos`, widget do site `/widget.js` + API pública por chave), migração `0003_widget_chaves`, rotas em `httpapi` e testes unitários + integração PostgreSQL. Retentativa assíncrona no worker fica para a fase do worker. |
| 6. Assinatura recorrente e gating | **Implementado (4.1.1-6)**: `internal/pagamento` (cliente Efí Pay: OAuth/mTLS, PIX `PUT/GET /v2/cob`, plano e assinatura `one-step` no cartão, cancelamento e notificações), `internal/assinatura` (contratação PIX/cartão, idempotência de cobrança pendente, upgrade mensal → anual com crédito proporcional, cancelamento, webhook `POST /webhooks/efipay` com token secreto + idempotência em `webhook_eventos`, confirmação/renovação e regularização do agente), manutenção no `cmd/worker` (expiração e renovação PIX) e gating de suspensão (`agentes.status = suspenso`). Usa as tabelas `assinaturas` e `pagamentos` já existentes; testes unitários (gateway falso, repositório fake) e integração PostgreSQL com API Efí falsa. |
| 7. Cadastro/login, wizard de treinamento e painel do empresário no app Flutter | **Implementado (4.1.1-7)**: app do empresário em `app/` (cadastro/login com refresh automático de token, onboarding da empresa, painel dos agentes, wizard de 9 passos com regras, catálogo, manual PDF, teste com o motor, ativação com PIX/upgrade/cancelamento e canais/widget), com Riverpod, go_router, `http`, `shared_preferences`, `file_picker` e testes de widget/API com servidor falso. |
| 8. Experiência do cliente no app Flutter | **Implementado (4.1.1-8)**: backend `internal/agendamento` (vitrine pública, horários livres respeitando dias/horários, intervalo, duração do item e conflitos, e marcação de horário), `canais.Service.ResolverWidget` (gating do widget reutilizado pela vitrine/agenda), migração `0004_agendamentos.sql`, rotas públicas `GET /v1/widget/{chave}`, `GET /v1/widget/{chave}/horarios` e `POST /v1/widget/{chave}/agendamentos`; app `telas/cliente/` (entrada por convite/link, catálogo, conversa e agendamento com tela de sucesso), providers e modelos do cliente, testes unitários, de integração PostgreSQL e de widget/API com servidor falso. |
| 9. Notificações push e deep links no app | **Implementado (4.1.1-9)**: backend `internal/push` (dispositivos em `dispositivos_push` via migração `0005_dispositivos_push.sql`, envio FCM HTTP v1 com conta de serviço/OAuth2 JWT RS256 e remoção automática de tokens inválidos), rotas `POST/DELETE /v1/dispositivos`, gatilhos em novo agendamento e pagamento confirmado (`rota = /painel`); app `core/push.dart` (Firebase Messaging via `--dart-define`, registro do aparelho após login, aviso em primeiro plano e navegação ao tocar) e `core/links_profundos.dart` (app_links + go_router: `theworldbusiness://cliente/<chave>` com aliases `convite`, `painel` e `agentes/<id>/wizard`, e `https://app.theworldbusiness.com.br/cliente/<chave>` ou `/convite/<chave>`; link inicial com prioridade sobre o portão), URL strategy limpa no web e configuração Android/iOS para deep links e push; testes unitários, de integração PostgreSQL e de widget com fakes. |
| 10. Analytics mobile, eventos e crash reporting | **Implementado (4.1.1-10)**: app `core/firebase.dart` (bootstrap único do Firebase via `--dart-define`: `FIREBASE_API_KEY/APP_ID/MESSAGING_SENDER_ID/PROJECT_ID`, opcionais `FIREBASE_MEASUREMENT_ID`/`FIREBASE_STORAGE_BUCKET`, `FIREBASE_VAPID_KEY` no web) e `core/telemetria.dart` (`Telemetria`/`TelemetriaFirebase` com Firebase Analytics/GA4 e Crashlytics, no-op seguro sem chaves e sem Crashlytics no web); catálogo de eventos de negócio (`login`, `sign_up`, `logout`, agentes, catálogo, teste, assinatura, Meta, cliente, agendamento, deep link, notificação), `screen_view` por rota nomeada via `ObservadorRotasTelemetria` no `go_router`, id pseudônimo do usuário na sessão, captura global de erros (`FlutterError.onError`, `PlatformDispatcher.instance.onError`, `runZonedGuarded`) e testes com `TelemetriaFake`. Sem mudança no backend. |
| 11. Publicar builds de teste (TestFlight e faixa interna do Google Play) | **Implementado (4.1.1-11)**: `app/android/app/build.gradle.kts` com assinatura de release por `android/key.properties` ou variáveis `ANDROID_KEYSTORE_PATH/PASSWORD/KEY_ALIAS/KEY_PASSWORD` (fallback para a chave de debug), nome do app "TheWorldBusiness" no Android e iOS, `release.yml` (tags `v*` e `workflow_dispatch`) com os jobs `android` (AAB + APK release com `--build-name`/`--build-number` e `--dart-define`s; envio do AAB à faixa interna do Google Play via conta de serviço quando `GOOGLE_PLAY_SERVICE_ACCOUNT_JSON` existe) e `ios` (runner macOS: `flutter build ios --no-codesign` sem segredos ou certificado/perfil + `xcodebuild archive`/`-exportArchive` + `fastlane pilot` para o TestFlight), artefatos por 30 dias e avisos sem credenciais; `app.yml` valida `flutter build appbundle --release` a cada push. Sem segredos reais nesta máquina: AAB/APK e `Runner.app` sem assinatura validados pelo próprio workflow. |
| 12. Submeter o app à App Store e ao Google Play (fichas, privacidade e políticas) | **Preparado (4.1.1-12)**: exclusão de conta no app (Painel → Excluir minha conta, com senha) e na API (`DELETE /v1/me`: confirma a senha, cancela assinaturas recorrentes no gateway e apaga usuário e dados em cascata; `internal/conta`, `store.Contas`, `conta_handlers.go`; testes unitários, `TestExclusaoDeContaComPostgres` e `app/test/conta_test.dart`), evento `excluir_conta` na telemetria; material de submissão em `app/lojas/` (fichas Google Play e App Store, respostas de Segurança dos Dados/App Privacy, Política de Privacidade, Termos de Uso e página de exclusão de conta em `.md` e `.html` prontos para hospedar, checklist e riscos). A submissão real (contas de desenvolvedor, ícone/capturas, dados cadastrais, URLs publicadas e revisão das lojas) depende do responsável. |
| 13. Base de produção | **Carregador pronto (4.1.1-13)** no repositório do Sistema (`Marcos-P-S-S-A/sistema`, commit `0947885`): `python manage.py carregar_base <arquivo.json>` (ou `-` para stdin) com `--dry-run`, validação com todos os erros por caminho do JSON, upsert idempotente em transação de `Servico` (`codigo`), `Empresa` (`cnpj`), `DivisaoPercentual` (uma por empresa; percentuais somando 100.00), `Estabelecimento` (`endereco`, coordenadas únicas, status, serviços) e `Funcionamento_Estabelecimento` (padrão seg–sex 09:00–18:00 / sáb 09:00–13:00 quando omitido, com aviso; regras do admin via `full_clean`), modelo `deploy/base_producao.exemplo.json`, guia `BASE_PRODUCAO.md` (inclui backup e carga via Docker Compose no servidor) e 14 testes. O preenchimento efetivo da produção depende dos dados reais das empresas/estabelecimentos e do acesso ao servidor, que não estava alcançável nesta máquina. |
| 14. Home no CMS e links mortos | **Implementado (4.1.1-14)** no repositório do Sistema (`Marcos-P-S-S-A/sistema`, commit `ac212ec`; site institucional, fora do backend Go): campos `texto_suporte`, `texto_comunidade` e `texto_contato` em `Pagina` (migração `0008_pagina_textos_home.py` com preenchimento dos textos atuais), home e contato lendo os textos do CMS com `linebreaks`, `PaginaAdmin` com `fieldsets` por seção, `tem_agendamentos_publicos` no `pagina_context`; menu completo em todas as páginas (`/#secao` fora da home) com botão mobile sempre presente, `home.html` (Minha conta) com menu padrão e atalhos funcionais (Meus agendamentos, Alterar e-mail, Alterar senha, Sair), "Preferências de cookies" com link real para `/cookies/` e botão de finalizar atendimento sem `href="#"`; 13 testes novos em `institucional` e `usuario` (27 no total). Deploy exige `python manage.py migrate`. |

As demandas operacionais (testes, agentes offline, vídeos com dados fictícios, credenciamento de 15 empresas locais) e a compra da RTX 3060 12 GB + Ollama (**última**) seguem a ordem da seção *Demandas* do planejamento.

---

## 13. Pontos em aberto (para confirmar)

1. Host definitivo da API (`api.theworldbusiness.com.br`) e do app web.
2. Nome do repositório remoto no GitHub (`Marcos-P-S-S-A/theworldbusiness`) e visibilidade (público/privado).
3. Modelo do Ollama a usar (`OLLAMA_MODEL`) — definido na última demanda (RTX 3060 12 GB); o Ollama já está instalado no servidor.
4. Provedor de e-mail transacional (o Sistema já usa Zoho) para verificação de conta e recuperação de senha.
5. Estratégia de compra in-app do app (compras nativas das lojas x gateway no web) — definida na fase do app.
