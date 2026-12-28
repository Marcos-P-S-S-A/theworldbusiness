import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:material_ui/material_ui.dart';

import 'core/armazenamento.dart';
import 'core/links_profundos.dart';
import 'core/push.dart';
import 'core/telemetria.dart';
import 'core/url_strategy_stub.dart' if (dart.library.js_interop) 'core/url_strategy_web.dart';
import 'estado/providers.dart';
import 'rotas.dart';
import 'tema.dart';

/// Mensageiro global para exibir os avisos de notificações push em qualquer tela.
final chaveMensageiro = GlobalKey<ScaffoldMessengerState>();

Future<void> main() async {
  WidgetsFlutterBinding.ensureInitialized();
  configurarUrlWeb();
  // Telemetria (Firebase Analytics/GA4 e Crashlytics): sem as chaves FIREBASE_* fica desligada.
  await telemetriaGlobal.iniciar();
  configurarCapturaDeErros(telemetriaGlobal);
  final armazenamento = await ArmazenamentoPreferencias.abrir();
  runZonedGuarded(
    () => runApp(TheWorldBusinessApp(armazenamento: armazenamento)),
    (erro, pilha) => telemetriaGlobal.registrarErro(erro, pilha, contexto: 'zona', fatal: true),
  );
}

/// Aplicativo TheWorldBusiness (empresário: cadastro/login, wizard e painel;
/// cliente: catálogo, conversa e agendamento; deep links e push).
class TheWorldBusinessApp extends StatelessWidget {
  const TheWorldBusinessApp({super.key, required this.armazenamento, this.overrides = const []});

  final Armazenamento armazenamento;

  /// Sobrescritas extras de providers (usadas nos testes para injetar HTTP, links e push falsos).
  final List<Override> overrides;

  @override
  Widget build(BuildContext context) {
    return ProviderScope(
      overrides: [armazenamentoProvider.overrideWithValue(armazenamento), ...overrides],
      child: const _Aplicativo(),
    );
  }
}

class _Aplicativo extends ConsumerStatefulWidget {
  const _Aplicativo();

  @override
  ConsumerState<_Aplicativo> createState() => _AplicativoState();
}

class _AplicativoState extends ConsumerState<_Aplicativo> {
  final List<StreamSubscription<dynamic>> _assinaturas = [];
  bool _iniciado = false;
  String? _tokenPush;
  String? _tokenRegistrado;

  @override
  void initState() {
    super.initState();
    ref.listenManual(sessaoProvider, (anterior, atual) {
      final eraAutenticado = anterior?.autenticado ?? false;
      if (atual.autenticado && !eraAutenticado) {
        final token = _tokenPush;
        if (token != null) _registrarTokenPush(token);
      }
      if (!atual.autenticado) _tokenRegistrado = null;
    });
    Future.microtask(_iniciarLinksEPush);
  }

  @override
  void dispose() {
    for (final assinatura in _assinaturas) {
      assinatura.cancel();
    }
    super.dispose();
  }

  Future<void> _iniciarLinksEPush() async {
    if (_iniciado) return;
    _iniciado = true;
    final links = ref.read(fonteLinksProvider);
    final push = ref.read(servicoPushProvider);
    _assinaturas.add(links.links.listen(_abrirLink));
    _assinaturas.add(push.tokens.listen(_aoTokenPush));
    _assinaturas.add(push.mensagens.listen(_aoMensagemPush));
    _assinaturas.add(push.abertas.listen(_abrirMensagemPush));
    try {
      final inicial = await links.linkInicial();
      if (inicial != null) _abrirLink(inicial);
    } catch (_) {
      // Sem link inicial (ou plataforma sem suporte): o app abre normalmente.
    }
    try {
      await push.iniciar();
    } catch (_) {
      // Push é opcional: o app continua funcionando sem notificações.
    }
    try {
      await ref.read(telemetriaProvider).iniciar();
    } catch (_) {
      // Telemetria é opcional: nunca derruba o app.
    }
  }

  void _abrirLink(Uri uri) {
    final rota = rotaDeLink(uri);
    if (rota == null) return;
    ref.read(telemetriaProvider).registrarEvento(Eventos.deepLinkAberto, {'rota': rota});
    _navegar(rota);
  }

  void _abrirMensagemPush(MensagemPush mensagem) {
    final rota = rotaParaNavegacao(mensagem.rota);
    if (rota == null) return;
    ref.read(telemetriaProvider).registrarEvento(Eventos.notificacaoAberta, {'rota': rota});
    _navegar(rota);
  }

  void _navegar(String rota) {
    Future.microtask(() {
      if (!mounted) return;
      ref.read(roteadorProvider).go(rota);
    });
  }

  void _aoTokenPush(String token) {
    _tokenPush = token;
    _registrarTokenPush(token);
  }

  Future<void> _registrarTokenPush(String token) async {
    if (!mounted || !ref.read(sessaoProvider).autenticado) return;
    if (_tokenRegistrado == token) return;
    _tokenRegistrado = token;
    try {
      await ref.read(apiProvider).registrarDispositivo(token, plataformaAtual());
    } catch (_) {
      _tokenRegistrado = null; // tenta novamente no próximo token/login
    }
  }

  void _aoMensagemPush(MensagemPush mensagem) {
    final texto = mensagem.texto;
    if (texto.isEmpty) return;
    chaveMensageiro.currentState?.showSnackBar(
      SnackBar(content: Text(texto), behavior: SnackBarBehavior.floating),
    );
  }

  @override
  Widget build(BuildContext context) {
    final roteador = ref.watch(roteadorProvider);
    return MaterialApp.router(
      title: 'TheWorldBusiness',
      debugShowCheckedModeBanner: false,
      theme: construirTema(),
      routerConfig: roteador,
      scaffoldMessengerKey: chaveMensageiro,
    );
  }
}
