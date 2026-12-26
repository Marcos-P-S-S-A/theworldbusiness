# Deploy — TheWorldBusiness (servidor próprio)

O deploy roda pelo GitHub Actions a cada push em `main` que altere `backend/**` ou `deploy/**` (workflow **Backend**: `test` → `imagem` → `deploy`), depois que os testes unitários e o teste de integração com PostgreSQL passam e a imagem é publicada no GHCR.

## Pré-requisitos no servidor (uma vez)

- Ubuntu 24.04 LTS com Docker Engine + plugin `docker compose` e `git`.
- Usuário de deploy com permissão para usar o Docker (ex.: no grupo `docker`) e chave SSH pública autorizada em `~/.ssh/authorized_keys`.
- Pasta do projeto clonada do repositório (ex.: `/opt/theworldbusiness`):

```sh
sudo mkdir -p /opt/theworldbusiness
sudo chown "$USER" /opt/theworldbusiness
git clone https://github.com/Marcos-P-S-S-A/theworldbusiness.git /opt/theworldbusiness
cd /opt/theworldbusiness
cp deploy/.env.example deploy/.env
# edite deploy/.env e preencha DB_PASSWORD, JWT_SECRET e os demais segredos
chmod 600 deploy/.env
```

- Se o pacote do GHCR estiver **privado**, faça login uma vez no servidor com um token do GitHub com `read:packages`:
  `echo "<token>" | docker login ghcr.io -u Marcos-P-S-S-A --password-stdin`
  (em repositório público, a imagem pode ser tornada pública nas configurações do pacote no GitHub e o login deixa de ser necessário).
- O PostgreSQL do TheWorldBusiness sobe no próprio Compose, publicado só em `127.0.0.1:5433` (o PostgreSQL do Sistema usa a 5432). O `api` escuta em `127.0.0.1:8081` para o Nginx/Cloudflare na frente.
- O **Ollama** já está instalado no servidor (porta `11434` no host); o Compose aponta `OLLAMA_URL=http://host.docker.internal:11434` com `host-gateway`. Preencha `OLLAMA_MODEL` em `deploy/.env` (ex.: `llama3.1:8b`, instalado no servidor com `ollama pull llama3.1:8b`) para o motor usar o LLM local; vazio mantém o respondedor determinístico. Se o Ollama/modelo falhar, o motor cai no determinístico e registra aviso no log do `api`.

## Segredos no GitHub (Settings → Secrets and variables → Actions)

| Segredo | Uso |
|---|---|
| `DEPLOY_HOST` | IP ou host do servidor |
| `DEPLOY_USER` | usuário SSH do deploy |
| `DEPLOY_SSH_KEY` | chave privada SSH (ed25519, sem passphrase) cuja pública está no servidor |
| `DEPLOY_PATH` | caminho do clone no servidor (ex.: `/opt/theworldbusiness`) |
| `DEPLOY_PORT` | opcional; porta SSH (padrão `22`) |

Sem esses segredos o job `deploy` apenas registra um aviso e **não falha** — o CI continua validando e publicando a imagem.

## O que o deploy faz

1. `git fetch --prune origin main && git reset --hard origin/main` na pasta do clone (o checkout do servidor é espelho do repositório; não edite arquivos versionados por lá).
2. `docker compose -f deploy/docker-compose.yml --env-file deploy/.env pull migrate api worker` com `IMAGE_TAG=sha-<7 primeiros do commit>` (tags disponíveis no GHCR: `sha-<7>`, `latest` e, em tags `v*`, `X.Y.Z` e `X.Y`).
3. `docker compose ... up -d --remove-orphans`: o serviço `migrate` aplica as migrações SQL e encerra; `api` e `worker` só sobem com `service_completed_successfully`.
4. Remove imagens sem uso com mais de 7 dias (`docker image prune -af --filter until=168h`), preservando imagens recentes para rollback.

O deploy também pode ser disparado manualmente em **Actions → Backend → Run workflow** (escolha `main`; pushes diretos não passam por ele).

## Rollback

No servidor, dentro da pasta do clone:

```sh
IMAGE_TAG=sha-<commit-anterior> docker compose -f deploy/docker-compose.yml --env-file deploy/.env up -d --remove-orphans
```

## Verificação

```sh
docker compose -f deploy/docker-compose.yml --env-file deploy/.env ps
curl -i http://127.0.0.1:8081/healthz
curl -i http://127.0.0.1:8081/readyz
```

O `readyz` faz ping no PostgreSQL; se retornar `503`, verifique `docker compose logs db migrate api`.

## Primeiro deploy manual (alternativa ao workflow)

```sh
docker compose -f deploy/docker-compose.yml --env-file deploy/.env pull migrate api worker
docker compose -f deploy/docker-compose.yml --env-file deploy/.env up -d
```
