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

## Meta (WhatsApp, Messenger e Instagram), webhook e widget

Canais Meta são configurados por variáveis de ambiente em `deploy/.env` (o Compose já passa o `env_file` para `api` e `worker`):

1. **App na Meta** (developers.facebook.com): crie/abra o app com os produtos Messenger, Instagram (Instagram API / mensagens) e WhatsApp Business. Copie **App ID** e **App Secret** para `META_APP_ID` e `META_APP_SECRET`.
2. **URL pública da API**: `API_PUBLIC_URL` (ex.: `https://api.theworldbusiness.com.br`, sem barra final). O redirect URI do OAuth é `API_PUBLIC_URL + /v1/canais/meta/callback`; cadastre-o em *Facebook Login → Configurações*.
3. **Webhook**: no painel da Meta, cadastre a URL de callback `https://<API_PUBLIC_URL>/webhooks/meta` e um **Verify token** igual a `META_WEBHOOK_VERIFY_TOKEN`; assine os campos `messages` e `messaging_postbacks`. A API responde à verificação (`GET /webhooks/meta`) e inscreve automaticamente as páginas/WABA encontradas no OAuth (`{page-id}/subscribed_apps`, `{waba-id}/subscribed_apps`).
4. **Chave de cifra**: gere `TOKEN_ENCRYPTION_KEY` com `openssl rand -hex 32`. É **obrigatória em produção** (a API não sobe sem ela) e cifra com AES-256-GCM os tokens dos canais em `canais.credenciais_cifradas`. Trocar a chave depois de canais conectados exige reconectá-los (os tokens antigos deixam de poder ser decifrados).
5. **Opcionais**: `META_GRAPH_VERSION` (padrão `v21.0`), `META_GRAPH_URL` (padrão `https://graph.facebook.com`) e `META_OAUTH_URL` (padrão `https://www.facebook.com`).

Com `META_APP_ID`/`META_APP_SECRET` vazios a API sobe normalmente e avisa no log; OAuth e webhook respondem `503 meta_nao_configurada`, enquanto o widget do site continua funcionando.

**Widget do site**: cada agente nasce com um canal `widget` conectado cuja chave pública (`identificador_externo`, 64 hex) aparece em `GET /v1/agentes/{id}/canais`. No site do cliente, inclua:

```html
<script src="https://<API_PUBLIC_URL>/widget.js" data-chave="<CHAVE_DO_AGENTE>" async></script>
```

O widget só atende agente **publicado** e com **assinatura ativa**; pode ser testado com `curl -i https://<API_PUBLIC_URL>/widget.js`.

Verificação rápida no servidor:

```sh
curl -i "http://127.0.0.1:8081/healthz"
curl -i "http://127.0.0.1:8081/webhooks/meta?hub.mode=subscribe&hub.verify_token=<META_WEBHOOK_VERIFY_TOKEN>&hub.challenge=teste"   # 200 "teste"
curl -i "http://127.0.0.1:8081/widget.js"
```

## Efí Pay (assinatura recorrente: PIX e cartão)

A contratação de assinaturas, o webhook de pagamentos e a manutenção recorrente do `worker` usam as APIs da Efí Pay (PIX e Cobranças/Assinaturas):

1. **Credenciais**: na conta Efí (API → Aplicações), copie `Client-Id` e `Client-Secret` para `EFIPAY_CLIENT_ID` e `EFIPAY_CLIENT_SECRET` e escolha `EFIPAY_AMBIENTE` (`producao` no servidor; `homologacao` em desenvolvimento/testes).
2. **Certificado mTLS**: a Efí exige o certificado `.p12` da aplicação em todas as chamadas. Converta-o para PEM (`openssl pkcs12 -in cert.p12 -nodes -out cert.pem`; para a chave, `openssl pkcs12 -in cert.p12 -nocerts -nodes -out key.pem`), coloque `efi-cert.pem` e `efi-key.pem` em `deploy/certs/` (fora do Git; montado em `/certs` no `api` e no `worker`) e defina `EFIPAY_CERT_PEM=/certs/efi-cert.pem` e `EFIPAY_KEY_PEM=/certs/efi-key.pem`.
3. **PIX**: cadastre a chave PIX recebedora em `EFIPAY_PIX_CHAVE` (obrigatória para cobranças PIX; a API cadastra o webhook da chave automaticamente em `PUT /v2/webhook/{chave}`). Cada PIX expira em 1 hora.
4. **Webhook**: defina um segredo em `EFIPAY_WEBHOOK_TOKEN`. A URL `https://<API_PUBLIC_URL>/webhooks/efipay?token=<EFIPAY_WEBHOOK_TOKEN>` é enviada à Efí como `notification_url` (metadados das assinaturas) e cadastrada como webhook PIX; o token é conferido em tempo constante e o pagamento é sempre reconfirmado no gateway (`GET /v2/cob/{txid}` ou `GET /v1/notification/{token}`).
5. **Cartão recorrente**: o `payment_token` é gerado no app/web com a biblioteca JavaScript da Efí (`reuse: true`); o backend nunca recebe os dados crus do cartão. A API cria o plano (mensal: intervalo 1 mês, 120 repetições; anual: intervalo 12 meses, 10 repetições) e a assinatura pela rota `one-step`; o cliente envia `payment_token`, dados do pagador (nome, CPF, e-mail, telefone, nascimento) e, opcionalmente, endereço de cobrança.
6. **Planos**: **mensal** R$ 199,90/mês (`19990` centavos, ciclo de 1 mês); **anual** R$ 149,90/mês pagos pelo ano inteiro (`179880` centavos, ciclo de 12 meses). **Upgrade** mensal → anual: o tempo restante do mês já pago vira crédito proporcional descontado da primeira cobrança do plano anual; o novo ciclo de 12 meses começa na confirmação do pagamento.
7. **Worker**: a cada 10 minutos o `worker` expira assinaturas vencidas (e suspende o agente publicado pelo gating) e gera a cobrança PIX de renovação das assinaturas que vencem em até 3 dias (o cartão é renovado automaticamente pela Efí). O PIX pendente aparece em `GET /v1/agentes/{id}/assinatura` (`pagamento_pendente`). Pagamento confirmado reativa a assinatura e republica o agente que estava `suspenso`.

Sem `EFIPAY_CLIENT_ID`/`EFIPAY_CLIENT_SECRET` a API e o worker sobem avisando no log; a contratação e o webhook respondem `503 pagamento_nao_configurado` e o worker apenas expira assinaturas vencidas.

## Notificações push (Firebase) e deep links

O backend registra os aparelhos/navegadores do usuário logado (`POST /v1/dispositivos`; `DELETE /v1/dispositivos` no logout) e envia push pelo **Firebase Cloud Messaging (HTTP v1)** em dois eventos: **novo agendamento** marcado pelo cliente e **pagamento confirmado** da assinatura — ambos com `data.rota = /painel` para o app abrir o painel ao tocar na notificação.

1. **Backend**: crie o projeto no Firebase (Console → Configurações do projeto → Contas de serviço → *Gerar nova chave privada*), salve o JSON em `deploy/certs/firebase-sa.json` (fora do Git; montado em `/certs` no `api`) e defina em `deploy/.env`:
   ```sh
   FIREBASE_SERVICE_ACCOUNT_JSON=/certs/firebase-sa.json
   FIREBASE_PROJECT_ID=<project_id do Firebase>
   # opcional: FCM_API_URL (padrão https://fcm.googleapis.com)
   ```
   Sem essas variáveis a API sobe avisando no log; os dispositivos continuam sendo registrados, mas nenhum push é enviado. Tokens recusados pelo FCM (aparelho desinstalou, token expirou) são removidos automaticamente. A chave de serviço é lida no arranque: o `api` precisa ser reiniciado após alterá-la.
2. **App**: o build do Flutter recebe as opções do Firebase por `--dart-define` (funcionam em Android, iOS e web sem `google-services.json`):
   ```sh
   flutter build web --release \
     --dart-define=FIREBASE_API_KEY=... --dart-define=FIREBASE_APP_ID=... \
     --dart-define=FIREBASE_MESSAGING_SENDER_ID=... --dart-define=FIREBASE_PROJECT_ID=... \
     --dart-define=FIREBASE_VAPID_KEY=<chave Web Push do Firebase> \
     --dart-define=API_BASE_URL=https://api.theworldbusiness.com.br
   ```
   no Android/iOS os mesmos `FIREBASE_*` (sem `FIREBASE_VAPID_KEY`, que é só do web) habilitam o registro do aparelho. Sem as chaves o app funciona normalmente, apenas sem push. As mesmas chaves também ligam o **Analytics/GA4 e o Crashlytics** (4.1.1-10; `FIREBASE_MEASUREMENT_ID` é opcional); para relatórios de crash com símbolos no Android é preciso aplicar o plugin Gradle do Crashlytics com o `google-services.json` na publicação (4.1.1-13). No iOS, habilite a capability **Push Notifications** e envie a chave APNs no Firebase; no Android 13+ o app pede a permissão de notificações.
3. **Deep links**:
   - Esquema próprio: `theworldbusiness://cliente/<chave>`, `theworldbusiness://convite/<chave>`, `theworldbusiness://painel` e `theworldbusiness://agentes/<id>/wizard`. Já funciona no Android (intent filters no `AndroidManifest.xml`) e no iOS (`CFBundleURLTypes` no `Info.plist`).
   - Web: o app usa URLs limpas (`usePathUrlStrategy`), então `https://app.theworldbusiness.com.br/cliente/<chave>` (e `/convite/<chave>`) abre direto o atendimento do cliente. O servidor do app web precisa devolver `index.html` para essas rotas (fallback de SPA no Nginx/Firebase Hosting).
   - Android App Links (`https://app.theworldbusiness.com.br/cliente/<chave>` com `autoVerify`): publique `https://app.theworldbusiness.com.br/.well-known/assetlinks.json` com a impressão digital SHA-256 da chave de assinatura do app. No iOS, Universal Links exigem `apple-app-site-association` no domínio e a capability *Associated Domains* (`applinks:app.theworldbusiness.com.br`).

## Segredos no GitHub (Settings → Secrets and variables → Actions)

| Segredo | Uso |
|---|---|
| `DEPLOY_HOST` | IP ou host do servidor |
| `DEPLOY_USER` | usuário SSH do deploy |
| `DEPLOY_SSH_KEY` | chave privada SSH (ed25519, sem passphrase) cuja pública está no servidor |
| `DEPLOY_PATH` | caminho do clone no servidor (ex.: `/opt/theworldbusiness`) |
| `DEPLOY_PORT` | opcional; porta SSH (padrão `22`) |

Sem esses segredos o job `deploy` apenas registra um aviso e **não falha** — o CI continua validando e publicando a imagem.

## Builds de teste (TestFlight e Google Play) — 4.1.1-11

O workflow **Release (TestFlight e Google Play)** (`.github/workflows/release.yml`) gera os builds de distribuição do app e, quando as credenciais existem, publica na **faixa interna do Google Play** e no **TestFlight**. Ele roda em tags `v*` (`git tag v1.0.0 && git push origin v1.0.0`) ou manualmente (Actions → *Release (TestFlight e Google Play)* → *Run workflow*, com versão/número do build opcionais e opção de desmarcar o envio a cada loja).

- **Sem credenciais** o workflow continua útil: o Android gera `app-release.aab` + `app-release.apk` (AAB assinado com a chave de debug, só para validação — o Google Play recusa) e o iOS compila `Runner.app` sem assinatura; ambos ficam como artefatos e o envio à loja é apenas avisado. O `app.yml` também roda `flutter build appbundle --release` em cada push.
- **Versão**: `--build-name` vem da tag (`v1.2.3` → `1.2.3`), do campo `build_name` ou do `pubspec.yaml`; `--build-number` (versionCode/CFBundleVersion) é o campo `build_number` ou o número da execução do workflow (`GITHUB_RUN_NUMBER`), sempre crescente — para o Google Play cada envio precisa de um `versionCode` maior que o anterior.
- **API e Firebase no build**: o workflow passa `--dart-define=API_BASE_URL` (variável `API_BASE_URL`; padrão `https://api.theworldbusiness.com.br`) e as variáveis `FIREBASE_API_KEY`, `FIREBASE_APP_ID`, `FIREBASE_MESSAGING_SENDER_ID`, `FIREBASE_PROJECT_ID`, `FIREBASE_MEASUREMENT_ID` e `FIREBASE_STORAGE_BUCKET`, quando cadastradas em *Settings → Secrets and variables → Actions → Variables*.

### Android — keystore e Google Play

1. Gere uma vez a chave de upload (guarde o `.jks` e as senhas em cofre; sem ela não é possível publicar atualizações do mesmo app):
   ```sh
   keytool -genkey -v -keystore upload-keystore.jks -keyalg RSA -keysize 2048 -validity 10000 -alias upload
   base64 -w0 upload-keystore.jks > upload-keystore.jks.b64
   ```
   Para builds locais assinados, crie `app/android/key.properties` (fora do Git):
   ```properties
   storeFile=/caminho/absoluto/upload-keystore.jks
   storePassword=...
   keyAlias=upload
   keyPassword=...
   ```
   (o `app/android/app/build.gradle.kts` também aceita as variáveis `ANDROID_KEYSTORE_PATH`, `ANDROID_KEYSTORE_PASSWORD`, `ANDROID_KEY_ALIAS` e `ANDROID_KEY_PASSWORD`; sem elas o release sai assinado em debug). A impressão digital SHA-256 dessa chave (`keytool -list -v -keystore upload-keystore.jks -alias upload`) é a que vai no `assetlinks.json` dos App Links (ver seção de push e deep links).
2. Segredos no GitHub: `ANDROID_KEYSTORE_BASE64` (conteúdo do `.b64`), `ANDROID_KEYSTORE_PASSWORD`, `ANDROID_KEY_ALIAS` e `ANDROID_KEY_PASSWORD`.
3. Google Play Console → *Setup → API access*: crie/associe um projeto no Google Cloud, uma **conta de serviço** com acesso de release ao app e baixe o JSON. Guarde o conteúdo em `GOOGLE_PLAY_SERVICE_ACCOUNT_JSON`. O primeiro AAB precisa ser enviado manualmente pelo Console para criar o app (`br.com.theworldbusiness`); depois o workflow envia o AAB à faixa **internal** (`status: completed`, via `r0adkll/upload-google-play`).
4. Cadastre os e-mails dos testadores em *Testing → Internal testing → Testers* para distribuir a faixa interna.

### iOS — certificado, perfil e TestFlight

1. No Apple Developer (equipe `IOS_TEAM_ID`): crie o App ID `br.com.theworldbusiness` e o app no App Store Connect; gere um certificado **Apple Distribution** (exporte `.p12` com senha) e um **provisioning profile App Store** para o bundle id.
2. Segredos: `IOS_CERTIFICATE_BASE64` (`.p12` em base64), `IOS_CERTIFICATE_PASSWORD`, `IOS_PROVISIONING_PROFILE_BASE64` (`.mobileprovision` em base64) e `IOS_TEAM_ID`.
3. App Store Connect → *Users and Access → Integrations → App Store Connect API*: gere uma chave (função *App Manager* ou *Admin*) e guarde `APPSTORE_KEY_ID`, `APPSTORE_ISSUER_ID` e o conteúdo do `.p8` em `APPSTORE_PRIVATE_KEY`.
4. O job instala o certificado e o perfil num keychain temporário, roda `flutter build ios --config-only` (gera xcconfig/SPM com os dart-defines), `xcodebuild archive` + `xcodebuild -exportArchive` (assinatura manual, método `app-store-connect`) e envia o IPA ao TestFlight com `fastlane pilot upload --skip_waiting_for_build_processing true`. O processamento pela Apple é assíncrono; os testadores internos são configurados no App Store Connect.
5. Sem os segredos, o job só compila `flutter build ios --release --no-codesign` (valida a compilação no runner macOS) e publica o `Runner.app` compactado.

> O job iOS só roda no GitHub Actions (runner `macos-latest`); nesta máquina Windows o build Android é validado pelo CI. A primeira execução com credenciais reais deve ser acompanhada no console da Apple/Google.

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
