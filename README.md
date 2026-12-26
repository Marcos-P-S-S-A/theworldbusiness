# TheWorldBusiness

Sistema do TheWorldBusiness: agentes de IA que atendem e vendem no WhatsApp, Messenger, Instagram e no widget do site. Backend em **Go**, app em **Flutter** (Android, iOS e web), motor de conversa com LLM local via **Ollama** e assinatura recorrente com gating de status.

A arquitetura completa está em [`docs/arquitetura.md`](docs/arquitetura.md).

## Estrutura

```
backend/    API Go (cmd/api, cmd/worker) + pacotes internos + Dockerfile
app/        App Flutter (Android, iOS, web)
deploy/     docker-compose.yml e .env.example do servidor próprio
docs/       Documentação técnica (arquitetura.md)
.github/    Pipeline de CI (backend.yml; app.yml entra com o app)
```

## Requisitos

- Go 1.27+
- Flutter 3.50+ (Dart 3.14+)
- Docker + Docker Compose (PostgreSQL 16 em desenvolvimento)
- Ollama com a RTX 3060 12 GB — instalado por último, conforme a ordem das demandas

## Desenvolvimento local

Banco (PostgreSQL 16):

```sh
docker compose -f deploy/docker-compose.yml up -d db
```

Backend:

```sh
cd backend
cp .env.example .env    # preencha o que for necessário
go run ./cmd/api        # API em http://localhost:8080
go run ./cmd/worker     # worker de jobs assíncronos
```

Testes e verificações do backend:

```sh
cd backend
gofmt -l .
go vet ./...
go test ./...
go build ./...
```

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

## Deploy (servidor próprio compartilhado com o Sistema)

O `deploy/docker-compose.yml` sobe `db` (PostgreSQL 16), `api` (porta `127.0.0.1:8081`, atrás do Nginx) e `worker`, usando a imagem `ghcr.io/marcos-p-s-s-a/theworldbusiness-backend`.

```sh
docker compose -f deploy/docker-compose.yml --env-file deploy/.env up -d
```

## Andamento

As demandas seguem o *Planejamento Estratégico — The World Business* (seção 4.1 e checklist final *Demandas*):

- [x] 4.1.1-1 — Arquitetura do novo sistema e estrutura do repositório
- [ ] 4.1.1-2 — CI/CD (workflows `backend.yml` e `app.yml` criados; imagem/deploy a completar)
- [ ] 4.1.1-3 — API Go (em andamento)
- [ ] 4.1.1-4 — Motor de conversa com LLM local via Ollama
- [ ] 4.1.1-5 — Integrações Meta em Go
- [ ] 4.1.1-6 — Assinatura recorrente e gating de status
- [ ] 4.1.1-7 a 12 — App Flutter, push/deep links, analytics, builds de teste e lojas
- [ ] 4.1.1-13 — Base de produção
- [ ] 4.1.1-14 — Home no CMS e links mortos
- [ ] Demanda final — Comprar e instalar a RTX 3060 12 GB e subir o Ollama
