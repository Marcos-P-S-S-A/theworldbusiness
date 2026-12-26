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
- Ollama com a RTX 3060 12 GB — instalado por último, conforme a ordem das demandas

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
go run ./cmd/worker     # worker de jobs assíncronos (placeholder nesta etapa)
```

Sem `JWT_SECRET` no `.env`, a API em desenvolvimento usa um segredo aleatório efêmero (sessões expiram ao reiniciar); em `APP_ENV=production` o `JWT_SECRET` é obrigatório.

Testes e verificações do backend:

```sh
cd backend
gofmt -l .
go vet ./...
go test ./...           # unitários; integração é pulada sem TEST_DATABASE_URL
go build ./...
```

Teste de integração com PostgreSQL real (fluxo completo pela API: registo → login → empresa → agente → catálogo → chat de teste → manual PDF → gating de assinatura → publicação → isolamento entre usuários → refresh/logout):

```sh
docker exec theworldbusiness-db-1 createdb -U theworldbusiness theworldbusiness_test
# PowerShell:
$env:TEST_DATABASE_URL = "postgres://theworldbusiness:theworldbusiness@localhost:5433/theworldbusiness_test?sslmode=disable"
go test ./internal/httpapi/ -run TestAPIComPostgres -v
```

> O teste trunca as tabelas de domínio do banco apontado por `TEST_DATABASE_URL` — use sempre um banco separado (`theworldbusiness_test`), nunca o banco de desenvolvimento.

App:

```sh
cd app
flutter pub get
flutter run             # escolha o dispositivo (Chrome, Android, iOS)
flutter analyze
flutter test
```

O `cmd/api` expõe `GET /healthz` e `GET /readyz` para monitoramento.

> **Observação (Windows):** o caminho desta pasta contém `$` (`02 - $`). Nos testes do Flutter, o listener gerado pela ferramenta embute o caminho sem escapar o `$` e a compilação falha. Contorno local: mapeie a pasta para uma unidade sem `$` (`subst W: "<caminho>"`) e rode `flutter test` em `W:\app`. Na CI (Linux) o caminho não tem `$` e funciona normalmente.

## API (v1) — estado atual

Envelope de erro: `{"erro":{"codigo":"...","mensagem":"...","campos":{...}?}}`. Autenticação por `Authorization: Bearer <access token>` (JWT HS256, 15 min) + `refresh_token` opaco rotativo (30 dias).

- **Infraestrutura**: `GET /healthz`, `GET /readyz`
- **Autenticação**: `POST /v1/auth/registro`, `/login`, `/refresh`, `/logout`; `GET /v1/me`
- **Empresa**: `GET /v1/empresa`, `PUT /v1/empresa`
- **Agentes**: `GET/POST /v1/agentes`; `GET/PUT/DELETE /v1/agentes/{id}`; `POST /v1/agentes/{id}/teste` (chat de teste, motor determinístico); `POST /v1/agentes/{id}/publicar` (exige assinatura ativa; senão `402 assinatura_inativa`) e `/despublicar`; `PUT/DELETE /v1/agentes/{id}/manual` (PDF até 10 MB, multipart campo `arquivo`)
- **Catálogo**: `GET/POST /v1/agentes/{id}/catalogo` (máx. 10 itens); `PUT/DELETE /v1/catalogo/{itemId}`
- **Assinatura**: `GET /v1/planos` (público: `mensal` R$ 199,90/mês; `anual` R$ 149,90/mês, pago pelo ano inteiro); `GET /v1/agentes/{id}/assinatura`

Entram nas próximas demandas: webhooks/canais Meta e widget (4.1.1-5), cobrança Efí Pay e rotas de contratação/cancelamento (4.1.1-6) e o LLM via Ollama no motor (4.1.1-4).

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
- [ ] 4.1.1-4 — Motor de conversa com LLM local via Ollama
- [ ] 4.1.1-5 — Integrações Meta em Go
- [ ] 4.1.1-6 — Assinatura recorrente e gating (cobrança Efí Pay)
- [ ] 4.1.1-7 a 12 — App Flutter, push/deep links, analytics, builds de teste e lojas
- [ ] 4.1.1-13 — Base de produção
- [ ] 4.1.1-14 — Home no CMS e links mortos
- [ ] Demanda final — Comprar e instalar a RTX 3060 12 GB e subir o Ollama
