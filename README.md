# TheWorldBusiness

Sistema do TheWorldBusiness: agentes de IA que atendem e vendem no WhatsApp, Messenger, Instagram e no widget do site. Backend em **Go**, app em **Flutter** (Android, iOS e web), motor de conversa com LLM local via **Ollama** e assinatura recorrente com gating de status.

A arquitetura completa está em [`docs/arquitetura.md`](docs/arquitetura.md).

## Estrutura

```
backend/    API Go (cmd/api, cmd/worker, cmd/migrate) + pacotes internos + migrações SQL + Dockerfile
app/        App Flutter (Android, iOS, web)
deploy/     docker-compose.yml, .env.example e README (deploy/rollback) do servidor próprio
docs/       Documentação técnica (arquitetura.md)
.github/    Pipeline de CI (backend.yml; app.yml entra com o app)
```

## Requisitos

- Go 1.27+
- Flutter 3.50+ (Dart 3.14+)
- Docker + Docker Compose (PostgreSQL 16 em desenvolvimento)
- Ollama (LLM local) no servidor com a RTX 3060 12 GB — o cliente do Ollama no motor já está pronto (4.1.1-4); `OLLAMA_MODEL` vazio usa o respondedor determinístico

## Desenvolvimento local

Banco (PostgreSQL 16, publicado em `127.0.0.1:5433` para não conflitar com o PostgreSQL do Sistema na 5432):

```sh
docker compose -f deploy/docker-compose.yml up -d db
```

Backend:

```sh
cd backend
cp .env.example .env    # preencha o que for necessário
go run ./cmd/migrate    # aplica as migrações SQL versionadas (idempotente)
go run ./cmd/api        # API em http://localhost:8080
go run ./cmd/worker     # worker: manutenção da assinatura recorrente a cada 10 min (expiração e renovação PIX)
```

Sem `JWT_SECRET` no `.env`, a API em desenvolvimento usa um segredo aleatório efêmero (sessões expiram ao reiniciar); em `APP_ENV=production` o `JWT_SECRET` é obrigatório. Sem `TOKEN_ENCRYPTION_KEY`, em desenvolvimento a API usa a chave fixa de desenvolvimento (e avisa no log); em produção a variável é obrigatória e cifra as credenciais dos canais.

Canais Meta e widget: com `META_APP_ID`/`META_APP_SECRET` vazios, a integração Meta fica desligada (OAuth e webhook respondem `503 meta_nao_configurada`) e a API avisa no log; o widget do site funciona sempre. Para conectar WhatsApp/Messenger/Instagram em desenvolvimento, preencha `META_APP_ID`, `META_APP_SECRET`, `META_WEBHOOK_VERIFY_TOKEN` (verify token cadastrado no painel da Meta) e `API_PUBLIC_URL` (o redirect URI do OAuth é `API_PUBLIC_URL + /v1/canais/meta/callback`). Passo a passo em [`deploy/README.md`](deploy/README.md).

Assinatura recorrente (Efí Pay): com `EFIPAY_CLIENT_ID`/`EFIPAY_CLIENT_SECRET` vazios, a contratação e o webhook respondem `503 pagamento_nao_configurado` e o worker só expira assinaturas vencidas. Para o fluxo completo em desenvolvimento/homologação, preencha `EFIPAY_CLIENT_ID`, `EFIPAY_CLIENT_SECRET`, `EFIPAY_AMBIENTE=homologacao`, `EFIPAY_PIX_CHAVE`, `EFIPAY_WEBHOOK_TOKEN` (a Efí chama `API_PUBLIC_URL/webhooks/efipay?token=<token>`) e, com certificado mTLS, `EFIPAY_CERT_PEM`/`EFIPAY_KEY_PEM` (PEM convertido do `.p12`). Os testes usam um servidor Efí falso (`httptest`) e não dependem de credenciais reais. Passo a passo em [`deploy/README.md`](deploy/README.md).

Motor de conversa: com `OLLAMA_MODEL` vazio, o chat de teste usa só o respondedor determinístico (catálogo + regras). Com `OLLAMA_MODEL` definido (ex.: `llama3.1:8b`), o motor monta o prompt com persona, regras do wizard, catálogo ativo, texto do manual PDF e histórico, chama o Ollama em `OLLAMA_URL` (`POST /api/chat`, timeout de 90 s, até 2 tentativas em falha transitória) e **cai no determinístico** se o Ollama falhar ou se a resposta citar preço/link fora dos dados; a saudação inicial (mensagem vazia) é sempre determinística. No arranque, a API apenas avisa no log se o Ollama/modelo não responder. Em desenvolvimento sem Ollama, os testes usam um servidor falso (`httptest`).

Testes e verificações do backend:

```sh
cd backend
gofmt -l .
go vet ./...
go test ./...           # unitários; integração é pulada sem TEST_DATABASE_URL
go build ./...
```

Testes de integração com PostgreSQL real (fluxo completo pela API — registo → login → empresa → agente → catálogo → chat de teste → manual PDF → gating de assinatura → publicação → isolamento entre usuários → refresh/logout; canais Meta e widget — OAuth com Graph API falsa, credenciais cifradas, widget, exclusão/reconexão de canais, conflito entre agentes, verificação do webhook, mensagens Messenger/WhatsApp/Instagram com idempotência e falha de envio; e a assinatura recorrente — contratação PIX, webhook de pagamento, upgrade mensal → anual com crédito, cartão recorrente com cancelamento, expiração/renovação do worker e gating de suspensão — usando uma API Efí falsa):

```sh
docker exec theworldbusiness-db-1 createdb -U theworldbusiness theworldbusiness_test
# PowerShell:
$env:TEST_DATABASE_URL = "postgres://theworldbusiness:theworldbusiness@localhost:5433/theworldbusiness_test?sslmode=disable"
go test ./internal/httpapi/ -run 'TestAPIComPostgres|TestIntegracoesMetaComPostgres|TestAssinaturaRecorrenteComPostgres|TestLLMComPostgres' -v
```

> O teste trunca as tabelas de domínio do banco apontado por `TEST_DATABASE_URL` — use sempre um banco separado (`theworldbusiness_test`), nunca o banco de desenvolvimento.

App:

```sh
cd app
flutter pub get
flutter run --dart-define=API_BASE_URL=http://localhost:8080   # escolha o dispositivo (Chrome, Android, iOS)
flutter analyze
flutter test
```

O app (demandas 4.1.1-7 a 4.1.1-10) já tem o lado do **empresário** — cadastro/login, onboarding da empresa, painel e wizard de treinamento em 9 passos (negócio, agente, atendimento, vendas, catálogo, instruções com manual PDF, contato, teste e ativar com assinatura PIX + canais Meta/widget) —, a **área do cliente** (`/cliente`/`/cliente/:chave`: catálogo, conversa com o agente e agendamento de horários) e **notificações push + deep links** (convite do cliente por `theworldbusiness://cliente/<chave>` ou `https://app.theworldbusiness.com.br/cliente/<chave>`, token registrado em `POST /v1/dispositivos`, aviso de novo agendamento/pagamento confirmado enviado pelo FCM), **telemetria** (eventos e telas no Firebase Analytics/GA4 e erros no Crashlytics, com as mesmas chaves `FIREBASE_*` por `--dart-define`; sem elas a coleta fica desligada) e **exclusão da conta** no painel (com senha; apaga empresa, agentes, catálogo, canais, conversas, agendamentos, assinaturas e dispositivos). Builds de teste para as lojas saem do workflow `Release (TestFlight e Google Play)` (`.github/workflows/release.yml`). Detalhes em [`app/README.md`](app/README.md) e [`deploy/README.md`](deploy/README.md). Os testes usam um servidor falso (`MockClient`) e não precisam do backend.

O `cmd/api` expõe `GET /healthz` e `GET /readyz` para monitoramento.

> **Observação (Windows):** o caminho desta pasta contém `$` (`02 - $`). Nos testes do Flutter, o listener gerado pela ferramenta embute o caminho sem escapar o `$` e a compilação falha. Contorno local: mapeie a pasta para uma unidade sem `$` (`subst W: "<caminho>"`) e rode `flutter test` em `W:\app`. Na CI (Linux) o caminho não tem `$` e funciona normalmente.

## API (v1) — estado atual

Envelope de erro: `{"erro":{"codigo":"...","mensagem":"...","campos":{...}?}}`. Autenticação por `Authorization: Bearer <access token>` (JWT HS256, 15 min) + `refresh_token` opaco rotativo (30 dias).

- **Infraestrutura**: `GET /healthz`, `GET /readyz`
- **Autenticação**: `POST /v1/auth/registro`, `/login`, `/refresh`, `/logout`; `GET /v1/me`
- **Empresa**: `GET /v1/empresa`, `PUT /v1/empresa`
- **Agentes**: `GET/POST /v1/agentes`; `GET/PUT/DELETE /v1/agentes/{id}`; `POST /v1/agentes/{id}/teste` (chat de teste: LLM local via Ollama quando `OLLAMA_MODEL` está definido, com fallback determinístico; sem ele, determinístico); `POST /v1/agentes/{id}/publicar` (exige assinatura ativa; senão `402 assinatura_inativa`) e `/despublicar`; `PUT/DELETE /v1/agentes/{id}/manual` (PDF até 10 MB, multipart campo `arquivo`)
- **Catálogo**: `GET/POST /v1/agentes/{id}/catalogo` (máx. 10 itens); `PUT/DELETE /v1/catalogo/{itemId}`
- **Canais Meta e widget**: `GET /v1/agentes/{id}/canais`; `POST /v1/agentes/{id}/canais/meta` (devolve `{"url": ...}` do login oficial da Meta; exige assinatura ativa); `GET /v1/canais/meta/callback` (retorno do OAuth; conecta WhatsApp, Messenger e Instagram e inscreve o webhook); `DELETE /v1/canais/{canalId}` (o canal `widget` não pode ser excluído); `GET /webhooks/meta` (verificação) e `POST /webhooks/meta` (eventos com assinatura `X-Hub-Signature-256` e idempotência); `GET /widget.js` e `POST /v1/widget/{chave}/mensagens` (chat do widget do site, só para agente publicado e com assinatura ativa)
- **Área do cliente (público por chave do widget)**: `GET /v1/widget/{chave}` (vitrine: agente, empresa, catálogo ativo e agenda); `GET /v1/widget/{chave}/horarios?item_id=&data=AAAA-MM-DD` (horários livres do item conforme dias/horários do agente, intervalo, duração e agendamentos já confirmados); `POST /v1/widget/{chave}/agendamentos` (marca um horário; `409 horario_indisponivel` em conflito, `422 validacao` para campos/horário fora da grade)
- **Notificações push (autenticado)**: `POST /v1/dispositivos` (`{token, plataforma}`: registra/atualiza o aparelho do usuário logado); `DELETE /v1/dispositivos` (`{token}`: remove o aparelho). O backend envia push pelo Firebase Cloud Messaging em novo agendamento e pagamento confirmado (sem `FIREBASE_SERVICE_ACCOUNT_JSON`/`FIREBASE_PROJECT_ID` o envio fica desligado e os dispositivos continuam registrados)
- **Conta**: `DELETE /v1/me` (`{"senha": "..."}`: exclui definitivamente a conta e os dados vinculados; cancela antes as assinaturas recorrentes no gateway)
- **Assinatura**: `GET /v1/planos` (público: `mensal` R$ 199,90/mês; `anual` R$ 149,90/mês, pago pelo ano inteiro); `GET /v1/agentes/{id}/assinatura` (mais recente do agente, com `pagamento_pendente` quando houver cobrança em aberto); `POST /v1/agentes/{id}/assinatura` (contrata PIX ou cartão recorrente — `payment_token` gerado no front com a biblioteca da Efí — ou faz upgrade mensal → anual com crédito proporcional; devolve `pix.copia_e_cola` no PIX); `POST /v1/assinaturas/{id}/cancelar`; `POST /webhooks/efipay?token=<EFIPAY_WEBHOOK_TOKEN>` (notificações de pagamento da Efí, com reconfirmação no gateway e idempotência). Sem `EFIPAY_CLIENT_ID`/`EFIPAY_CLIENT_SECRET`, as rotas de contratação e o webhook respondem `503 pagamento_nao_configurado`. O `cmd/worker` expira assinaturas vencidas (suspende o agente publicado) e gera a renovação PIX das que vencem em até 3 dias

As demandas 4.1.1-7 a 4.1.1-12 (app Flutter, push/deep links, analytics, builds de loja e submissão) estão no app; a 4.1.1-13 (carregador da base de produção) está no repositório do Sistema. A 4.1.1-14 (home no CMS e links mortos) foi feita no site institucional (repositório do Sistema, commit `ac212ec`).

## CI/CD

Pipelines em `.github/workflows`:

- **`backend.yml`** (push/PR em `backend/**` ou `deploy/**`, manual em *Actions → Backend → Run workflow*):
  1. `test` — sobe um `postgres:16` de serviço, roda `gofmt`, `go vet`, `go test ./... -count=1` (inclui o teste de integração com PostgreSQL) e `go build ./...`.
  2. `imagem` — constrói o `backend/Dockerfile` (binários `api`, `worker` e `migrate`); em `main` e tags `v*` publica `ghcr.io/marcos-p-s-s-a/theworldbusiness-backend` com `sha-<7>`, `latest` e semver. Em PR só valida o build.
  3. `deploy` — em push na `main`, após a imagem: SSH no servidor (`DEPLOY_HOST`, `DEPLOY_USER`, `DEPLOY_SSH_KEY`, `DEPLOY_PATH`, `DEPLOY_PORT`), `git reset --hard origin/main`, `docker compose pull` + `up -d` com `IMAGE_TAG=sha-<7>` (o `migrate` conclui antes de `api`/`worker`). Sem os segredos, o job apenas avisa e não falha.
- **`app.yml`** (push/PR em `app/**` ou manual): Java 17 + Flutter estável, `flutter analyze`, `flutter test`, `flutter build web --release` e `flutter build apk --debug`; o build web e o APK ficam como artefato `app-builds` por 14 dias.

Passo a passo do servidor, segredos, verificação e rollback: [`deploy/README.md`](deploy/README.md).

## Deploy (servidor próprio compartilhado com o Sistema)

O `deploy/docker-compose.yml` sobe `db` (PostgreSQL 16, `127.0.0.1:5433`), `migrate` (aplica as migrações e encerra), `api` (porta `127.0.0.1:8081`, atrás do Nginx) e `worker`, usando a imagem `ghcr.io/marcos-p-s-s-a/theworldbusiness-backend` (binários `api`, `worker` e `migrate` no mesmo Dockerfile). `api` e `worker` só sobem depois que `migrate` conclui com sucesso.

```sh
docker compose -f deploy/docker-compose.yml --env-file deploy/.env up -d
```

## Andamento

As demandas seguem o *Planejamento Estratégico — The World Business* (seção 4.1 e checklist final *Demandas*):

- [x] 4.1.1-1 — Arquitetura do novo sistema e estrutura do repositório
- [x] 4.1.1-2 — CI/CD (testes + integração PostgreSQL, imagem no GHCR, deploy SSH/Compose e builds web/APK; falta apenas cadastrar os segredos do servidor quando o host for definido)
- [x] 4.1.1-3 — API Go (auth, empresa, agentes, regras do wizard, catálogo, manual PDF, chat de teste determinístico, planos/assinatura com gating, migrações e testes)
- [x] 4.1.1-4 — Motor de conversa com LLM local via Ollama (`internal/llm` com timeout/retentativa, prompt com persona/regras/catálogo/manual PDF (`internal/pdftext`)/histórico, validação de preços e links, fallback determinístico e testes unitários + integração com PostgreSQL)
- [x] 4.1.1-5 — Integrações Meta em Go (`internal/meta` com OAuth Graph API, troca de tokens, descoberta/inscrição de páginas, Instagram e WhatsApp, envio de mensagens e verificação `X-Hub-Signature-256`; `internal/canais` com credenciais cifradas em AES-256-GCM, state assinado do OAuth, webhook idempotente por `webhook_eventos` respondendo pelo motor, canais por agente e widget do site `/widget.js` + API pública; migração `0003_widget_chaves`; testes unitários e integração PostgreSQL com Graph API falsa)
- [x] 4.1.1-6 — Assinatura recorrente e gating (Efí Pay: PIX e cartão recorrente via `internal/pagamento`; contratação, upgrade mensal → anual com crédito proporcional, cancelamento, webhook idempotente com reconfirmação no gateway, manutenção no `worker` com expiração e renovação PIX e suspensão/regularização do agente; testes unitários e integração PostgreSQL com API Efí falsa)
- [x] 4.1.1-7 — App Flutter do empresário (`app/`): cadastro/login com renovação automática de token, onboarding da empresa, painel dos agentes e wizard de treinamento em 9 passos (regras, catálogo, manual PDF, teste com o motor, ativação com PIX/upgrade/cancelamento e canais/widget), com testes de widget e de API usando um servidor falso
- [x] 4.1.1-8 — Experiência do cliente no app Flutter: backend `internal/agendamento` (vitrine pública do widget, horários livres e agendamento), migração `0004_agendamentos.sql` e rotas `GET /v1/widget/{chave}`, `GET /v1/widget/{chave}/horarios`, `POST /v1/widget/{chave}/agendamentos`; no app, área do cliente (`/cliente`) com entrada por convite/link, catálogo, conversa com o agente e agendamento com tela de sucesso; testes unitários, de integração PostgreSQL e de widget/API
- [x] 4.1.1-9 — Notificações push e deep links no app: backend `internal/push` (dispositivos em `dispositivos_push`, FCM HTTP v1 com conta de serviço, remoção de tokens inválidos, gatilhos em novo agendamento e pagamento confirmado), rotas `POST/DELETE /v1/dispositivos`; no app, `core/push.dart` (Firebase Messaging via `--dart-define`, registro do aparelho após login, aviso em primeiro plano e navegação ao tocar) e `core/links_profundos.dart` (`theworldbusiness://cliente/<chave>` e `https://app.theworldbusiness.com.br/cliente/<chave>`, link inicial com prioridade sobre o portão), URL strategy limpa no web e configuração Android/iOS; testes unitários, de integração PostgreSQL e de widget com fakes
- [x] 4.1.1-10 — Analytics mobile, eventos e crash reporting: app `core/firebase.dart` (bootstrap único do Firebase via `--dart-define`) e `core/telemetria.dart` (Firebase Analytics/GA4 e Crashlytics, no-op sem as chaves, sem crash reporting no web), eventos de negócio (login/cadastro/logout, agentes, catálogo, assinatura, Meta, cliente, agendamento, deep link, notificação), `screen_view` por rota nomeada, usuário pseudônimo na sessão, captura global de erros e testes com `TelemetriaFake`
- [x] 4.1.1-11 — Builds de teste (TestFlight e faixa interna do Google Play): assinatura de release Android (`android/key.properties` ou `ANDROID_KEYSTORE_*`), nome do app no Android/iOS, workflow `.github/workflows/release.yml` (tag `v*` ou manual) que gera AAB+APK e IPA e publica na faixa interna do Google Play (`GOOGLE_PLAY_SERVICE_ACCOUNT_JSON`) e no TestFlight (`IOS_*` + `APPSTORE_*`), com fallback sem credenciais (AAB em debug e `Runner.app` sem assinatura como artefatos), e `app.yml` validando o AAB release
- [x] 4.1.1-12 — Submissão à App Store e ao Google Play (fichas, privacidade e políticas): exclusão de conta no app e na API (`DELETE /v1/me`, `internal/conta`, cancelamento de assinaturas recorrentes e remoção em cascata, testes unitários/PostgreSQL/widget), evento `excluir_conta`; material pronto em `app/lojas/` (fichas Google Play e App Store, Segurança dos Dados/App Privacy, Política de Privacidade, Termos de Uso e página de exclusão de conta em `.md`/`.html`, checklist e riscos). A submissão real às lojas (contas de desenvolvedor, ícone/capturas, dados cadastrais e publicação das páginas) fica com o responsável
- [x] 4.1.1-13 — Base de produção (repositório do Sistema, commit `0947885`): comando `python manage.py carregar_base <arquivo.json>` com `--dry-run`, validação completa e upsert idempotente de serviços, empresas, divisões percentuais e estabelecimentos (com funcionamento), modelo em `deploy/base_producao.exemplo.json`, guia `BASE_PRODUCAO.md` e 14 testes. O preenchimento efetivo da produção depende dos dados reais e do acesso ao servidor
- [x] 4.1.1-14 — Home no CMS e links mortos (repositório do Sistema, commit `ac212ec`): textos de Suporte, Comunidade e Contato da home no CMS (`Pagina.texto_suporte/texto_comunidade/texto_contato`, migração `0008` com os textos atuais), home/contato com `linebreaks`, `PaginaAdmin` com fieldsets, menu completo em todas as páginas, "Minha conta" com atalhos funcionais e sem `href="#"`, preferências de cookies com link real e testes (27 no total no Sistema). Rodar `python manage.py migrate` no deploy
- [ ] Demanda final — Comprar e instalar a RTX 3060 12 GB e subir o Ollama
