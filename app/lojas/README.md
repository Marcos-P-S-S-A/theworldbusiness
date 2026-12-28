# Submissão às lojas (App Store e Google Play) — 4.1.1-12

Material pronto para enviar o app à **App Store** e à **Google Play**: fichas, política de privacidade, termos de uso, página de exclusão de conta e checklist dos formulários de privacidade/classificação. A submissão em si (contas de desenvolvedor, revisão da Apple/Google e publicação) depende de credenciais e dados cadastrais que só o responsável possui — nada foi enviado às lojas a partir desta máquina.

## O que tem nesta pasta

| Arquivo | Conteúdo |
|---|---|
| [`google-play.md`](google-play.md) | Ficha da Google Play (nome, descrições, novidades, gráficos, classificação e formulário de Segurança dos dados) |
| [`app-store.md`](app-store.md) | Ficha da App Store (nome, subtítulo, texto promocional, descrição, palavras-chave, privacidade do app e notas de revisão) |
| [`privacidade.md`](privacidade.md) / [`privacidade.html`](privacidade.html) | Política de Privacidade (LGPD) — publicar em `https://theworldbusiness.com.br/privacidade` |
| [`termos.md`](termos.md) / [`termos.html`](termos.html) | Termos de Uso — publicar em `https://theworldbusiness.com.br/termos` |
| [`exclusao-de-conta.md`](exclusao-de-conta.md) / [`exclusao-de-conta.html`](exclusao-de-conta.html) | Página de exclusão de conta — publicar em `https://theworldbusiness.com.br/exclusao-de-conta` |

Os `.md` são a fonte; os `.html` (tema escuro, prontos para hospedar) são gerados a partir deles. Campos entre `*[preencher antes de publicar]*` (razão social/CNPJ) precisam ser completados.

## Exclusão de conta (exigência das duas lojas)

- **No app**: Painel do empresário → **Excluir minha conta** → informar a senha atual → **Excluir conta**. O app chama `DELETE /v1/me` (`{ "senha": "..." }`), o servidor confirma a senha, cancela assinaturas recorrentes no gateway (melhor esforço, registrando falha em log) e apaga o usuário; empresa, agentes, regras, catálogo, canais, conversas, mensagens, assinaturas, pagamentos, agendamentos, dispositivos de push e tokens de sessão são removidos em cascata. A sessão local é encerrada e o app volta ao login.
- **Na web**: página `exclusao-de-conta.html` descreve o mesmo caminho no app e oferece exclusão por e-mail (`suporte@theworldbusiness.com.br`, resposta em até 15 dias).
- **Testes**: `backend/internal/conta/conta_test.go` (senha vazia/incorreta, cancelamento no gateway, falha do gateway, conta inexistente), `TestExclusaoDeContaComPostgres` (apaga tudo da Ana, preserva o Bruno, e-mail liberado, login e token antigos recusados), `app/test/conta_test.dart` (diálogo, validação local, senha errada, exclusão completa, evento `excluir_conta` na telemetria).

## Passo a passo — Google Play

1. **Conta e app**: Play Console (conta de desenvolvedor, US$ 25 único, verificação de identidade) → *Criar app*: nome `TheWorldBusiness`, idioma padrão Português (Brasil), tipo Aplicativo, gratuito, declarações de política.
2. **Ficha**: colar [`google-play.md`](google-play.md) em *Ficha principal da loja*. Criar/substituir o **ícone** (512 × 512) e gerar o **feature graphic** (1024 × 500) e as **capturas** (2–8) — ver "Pendências" abaixo.
3. **Formulários obrigatórios**: *Classificação de conteúdo* (questionário → Livre), *Público-alvo e conteúdo* (18+; o app não é direcionado a crianças), *Anúncios* (não contém anúncios), *Segurança dos dados* (usar a tabela de `google-play.md`), *Acesso ao app* (conta de demonstração para revisão).
4. **Build**: o workflow `Release (TestFlight e Google Play)` envia o AAB assinado à faixa **internal** quando `GOOGLE_PLAY_SERVICE_ACCOUNT_JSON` e os segredos `ANDROID_KEYSTORE_*` existem (ver `deploy/README.md`). O **primeiro** AAB pode precisar ser enviado manualmente pelo Console para criar o app; depois disso os envios são automáticos (tags `v*` ou execução manual do workflow).
5. **Teste interno**: cadastrar os e-mails dos testadores em *Testes → Teste interno*; quando estiver tudo certo, promover para produção (revisão do Google; apps novos com conta de desenvolvedor pessoal podem exigir teste fechado com 12+ testadores por 14 dias — confirmar as regras vigentes no Console).
6. **Índice de segurança e política de conteúdo de IA**: declarar que o app usa IA generativa (conversas dos agentes) e que o conteúdo é gerado a partir dos dados do próprio usuário.

## Passo a passo — App Store

1. **Conta e app**: Apple Developer Program (US$ 99/ano; para empresa, obter D-U-N-S) → App Store Connect → *Meus apps → +*: plataforma iOS, nome `TheWorldBusiness`, idioma principal Português (Brasil), bundle ID `br.com.theworldbusiness`, SKU `theworldbusiness-ios`.
2. **Ficha**: colar [`app-store.md`](app-store.md). Capturas obrigatórias de iPhone 6,9"/6,7" (e iPad 13" se o app rodar em iPad).
3. **Privacidade e classificação**: *Privacidade do app* com a tabela de `app-store.md` (sem rastreamento/ATT), *Classificação etária* (questionário → 4+), *Informações do app* (categoria Negócios, URL de suporte e política de privacidade).
4. **Build e TestFlight**: com os segredos `IOS_*` e `APPSTORE_*` configurados, o workflow `Release` gera o IPA assinado e o envia ao TestFlight (`fastlane pilot`). Sem os segredos, o job só compila o app sem assinatura no runner macOS. Testadores internos: *TestFlight → Interno* (até 100 pessoas da equipe); externos exigem aprovação da Apple.
5. **Revisão**: preencher *Notas de revisão* com a conta de demonstração e o convite da área do cliente; anexar explicação sobre a cobrança por PIX (ver risco abaixo). Enviar para revisão.
6. **App Store Server Notifications / conteúdo de IA**: declarar o uso de IA generativa nas notas de revisão (respostas geradas a partir do catálogo/regras do usuário, com identificação de atendimento automatizado).

## Pendências que dependem do responsável (fora do código)

- [ ] Contas de desenvolvedor Google Play e Apple Developer, com dados bancários/fiscais e contrato de app pago gratuito.
- [ ] Preencher razão social e CNPJ nos documentos legais (`*[preencher antes de publicar]*`) e criar as caixas `suporte@` e `privacidade@theworldbusiness.com.br`.
- [ ] Publicar `privacidade.html`, `termos.html` e `exclusao-de-conta.html` em `https://theworldbusiness.com.br/...` (depende do site/4.1.1-14) e conferir as URLs.
- [ ] **Ícone definitivo** do app (hoje é o ícone padrão do Flutter) e capturas de tela reais (Android e iOS) + feature graphic.
- [ ] **Crashlytics com símbolos**: aplicar o plugin Gradle do Crashlytics e o `google-services.json` na publicação (ver `deploy/README.md`).
- [ ] **Consentimento de rastreamento/analytics** no primeiro uso (LGPD; a coleta já só liga com as chaves Firebase e usa id pseudônimo).
- [ ] **Identificação de atendimento automatizado** nas respostas dos agentes (ex.: aviso de que o cliente fala com um assistente virtual) — revisar os prompts dos canais Meta.
- [ ] Conta de demonstração para as revisões (empresa com agente publicado + convite do cliente).

## Riscos e decisões a confirmar

1. **Cobrança por PIX fora do faturamento das lojas** — a assinatura é contratada e paga por PIX dentro do app (Efí Pay), sem compra in-app da Apple/Google. A Google Play exige o Play Billing para assinaturas de serviços digitais consumidos no app; a Apple (diretriz 3.1.1) também restringe, com exceções para apps empresariais/B2B e para serviços consumidos fora do app. Como o TheWorldBusiness é uma ferramenta de gestão B2B, há argumento para a exceção, mas **isso pode gerar rejeição na revisão**. Alternativas: (a) enquadrar e documentar o app como B2B nas notas de revisão; (b) contratar o plano apenas pelo site (fora do app) e deixar o app só para gestão; (c) oferecer compra in-app nas lojas (muda o modelo de faturamento e exige integração com StoreKit/Play Billing).
2. **Regras de teste fechado do Google Play** para contas de desenvolvedor pessoais (12 testadores por 14 dias) — verificar no Console antes de planejar a data de lançamento.
3. **Conteúdo gerado por IA e privacidade de clientes finais** — a Política de Privacidade já esclarece que o negócio usuário é o controlador dos dados dos clientes finais; manter os avisos de atendimento automatizado nos canais.

## Referências relacionadas

- Releases e assinatura: [`deploy/README.md`](../../deploy/README.md) (seções de push/Firebase e de builds de teste).
- App: [`app/README.md`](../README.md).
- Arquitetura e LGPD: [`docs/arquitetura.md`](../../docs/arquitetura.md) (§10 e §12).
