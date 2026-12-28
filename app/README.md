# TheWorldBusiness — App Flutter

Aplicativo do TheWorldBusiness (Android, iOS e web): área do **empresário** (cadastro/login, onboarding da empresa, painel dos agentes e wizard de treinamento em 9 passos) e área do **cliente** (catálogo, conversa com o agente e agendamento de horários). Toda a conversa é com a API Go (`/v1`); o app não fala com o banco nem com o Ollama.

## Estado atual (demandas 4.1.1-7 e 4.1.1-8)

- **Autenticação**: cadastro, login, logout, restauração da sessão ao abrir (tokens em `shared_preferences`), renovação automática do access token em 401 (`POST /v1/auth/refresh`) e tratamento do envelope de erro da API (`{"erro": {"codigo", "mensagem", "campos"}}`).
- **Onboarding**: sem empresa cadastrada, o app abre o formulário "Cadastre sua empresa" (nome, segmento CNAE, UF, municípios).
- **Painel do empresário**: dados da empresa, lista de agentes com status (rascunho/publicado/suspenso), ações de publicar/despublicar, excluir, criar novo agente e sair.
- **Wizard de treinamento (9 passos)**:
  1. **Negócio** — dados da empresa (mesmo formulário do onboarding).
  2. **Agente** — nome e apresentação.
  3. **Atendimento** — realiza agendamentos, modalidades, gerencia agenda, dias de funcionamento e horários por dia (abertura/fechamento/intervalo com seletor de hora 24h).
  4. **Vendas** — vende produtos e tipos de produto.
  5. **Catálogo** — até 10 itens (serviço, produto físico, produto virtual ou imóvel), com preço em reais, duração/unidade, link e ativo/inativo.
  6. **Instruções** — regras e limites (até 5.000 caracteres) e manual PDF (até 10 MB, via `file_picker`, enviado por multipart para `PUT /v1/agentes/{id}/manual`).
  7. **Contato** — responsável, WhatsApp do responsável e WhatsApp de transferência.
  8. **Teste** — chat simulado com o motor do agente (`POST /v1/agentes/{id}/teste`; mensagem vazia traz a saudação com a lista de preços).
  9. **Ativar** — status/publicação do agente, assinatura (planos mensal e anual pagos por PIX com copia-e-cola, upgrade mensal → anual com crédito, cancelamento e "Atualizar status") e canais (widget do site com chave pública e snippet de incorporação; conectar Meta gera o link de autorização; desconectar canais Meta).
- **Área do cliente (4.1.1-8)** — na tela de login, "Sou cliente — falar com um agente" abre `/cliente`: o cliente cola o link ou o código do convite (a chave pública de 64 caracteres do widget, que pode vir dentro de um link ou do snippet `<script ... data-chave="...">`) e abre `/cliente/:chave`. A tela do cliente tem abas:
  - **Catálogo** — itens ativos com preço, tipo, duração e link (itens sem duração em minutos/horas não são agendáveis).
  - **Conversar** — chat com o agente pela API pública do widget (`POST /v1/widget/{chave}/mensagens`), com contato anônimo persistido por chave.
  - **Agendar** (quando a agenda está aberta e há item agendável) — serviço, próximas datas de funcionamento, horários livres (`GET /v1/widget/{chave}/horarios`), nome e contato; confirmação em `POST /v1/widget/{chave}/agendamentos` com tela "Horário marcado!" e opção de novo agendamento; horário ocupado some da lista e conflitos mostram mensagem amigável. Convite inválido, agente não publicado e assinatura inativa têm mensagens próprias.
- **Fora desta entrega** (demandas seguintes): push/deep links (4.1.1-9), analytics/crash reporting (4.1.1-10), builds de loja e submissão (4.1.1-11/12). O cartão recorrente é contratado pelo site (o `payment_token` é gerado pela biblioteca JavaScript da Efí); no app a contratação é por PIX.

## Estrutura

```
lib/
├── main.dart                 # ProviderScope + MaterialApp.router
├── rotas.dart                # go_router (/login, /registro, /empresa, /painel, /agentes/:id/wizard, /cliente, /cliente/:chave)
├── tema.dart                 # tema escuro e cores de status
├── core/
│   ├── modelos.dart          # modelos da API + formatação/parse de reais e datas
│   ├── api_cliente.dart      # HTTP (Bearer, refresh em 401, multipart, envelope de erro)
│   ├── api.dart              # endpoints /v1
│   ├── armazenamento.dart    # SharedPreferences (produção) e memória (testes)
│   ├── erros.dart            # ApiException
│   └── rotulos.dart          # rótulos em pt-BR dos códigos da API
├── estado/providers.dart     # Riverpod: sessão, empresa, agentes, catálogo, assinatura, canais
└── telas/
    ├── portao_tela.dart      # decide login / empresa / painel
    ├── auth/                 # login e registro
    ├── empresa/              # empresa_tela.dart (onboarding/edição + FormularioEmpresa)
    ├── painel/               # painel do empresário
    ├── wizard/               # wizard_tela.dart + passo_*.dart (9 passos)
    ├── cliente/              # entrada por convite + tela do cliente (catálogo, conversa, agendamento)
    └── comuns.dart           # cartões, avisos, chips, confirmação, SnackBar
test/
├── apoio/servidor_fake.dart  # backend falso em memória (MockClient) que responde como a API Go
├── apoio/app_teste.dart      # helpers de pump/tap/digitar
├── widget_test.dart          # smoke da tela de login
├── fluxo_cadastro_login_test.dart
├── wizard_test.dart          # wizard completo, validação de regras, painel, upgrade PIX
├── cliente_test.dart         # fluxo do cliente (convite, catálogo, conversa, agendamento) e API pública
├── api_cliente_test.dart     # refresh em 401, erros 422, fluxo de API
└── modelos_test.dart         # reais, datas, JSON dos modelos
```

## Como rodar

```sh
flutter pub get
# API local (o backend Go em http://localhost:8080):
flutter run --dart-define=API_BASE_URL=http://localhost:8080
# Emulador Android usa 10.0.2.2 para acessar o host:
flutter run --dart-define=API_BASE_URL=http://10.0.2.2:8080
```

A URL padrão da API é `http://localhost:8080` e pode ser trocada em tempo de build com `--dart-define=API_BASE_URL=https://api.theworldbusiness.com.br` (no build web/APK do CI, ajuste conforme o ambiente).

## Testes e análise

```sh
flutter analyze
flutter test
flutter build web --release
flutter build apk --debug
```

Os testes usam um servidor falso (`http/testing.dart` `MockClient`) e armazenamento em memória — não precisam do backend nem de rede.

> **Windows:** se o caminho do projeto tiver `$` (ex.: `02 - $`), mapeie a pasta para uma unidade sem `$` antes de rodar os testes: `subst W: "<caminho>"` e rode `flutter test` em `W:\app`.
