import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import 'core/links_profundos.dart';
import 'core/telemetria.dart';
import 'estado/providers.dart';
import 'telas/auth/login_tela.dart';
import 'telas/auth/registro_tela.dart';
import 'telas/cliente/cliente_entrada_tela.dart';
import 'telas/cliente/cliente_tela.dart';
import 'telas/empresa/empresa_tela.dart';
import 'telas/painel/painel_tela.dart';
import 'telas/portao_tela.dart';
import 'telas/wizard/wizard_tela.dart';

/// Rotas do aplicativo (go_router). Cada rota tem um `name` usado como nome da
/// tela na telemetria (screen_view); o observador registra as visualizações.
final roteadorProvider = Provider<GoRouter>((ref) {
  final telemetria = ref.watch(telemetriaProvider);
  return GoRouter(
    initialLocation: '/',
    observers: [ObservadorRotasTelemetria(telemetria)],
    routes: [
      GoRoute(name: 'portao', path: '/', builder: (context, state) => const PortaoTela()),
      GoRoute(name: 'login', path: '/login', builder: (context, state) => const LoginTela()),
      GoRoute(name: 'registro', path: '/registro', builder: (context, state) => const RegistroTela()),
      GoRoute(name: 'empresa', path: '/empresa', builder: (context, state) => const EmpresaTela()),
      GoRoute(name: 'painel', path: '/painel', builder: (context, state) => const PainelTela()),
      GoRoute(
        name: 'wizard',
        path: '/agentes/:id/wizard',
        builder: (context, state) => WizardTela(agenteId: state.pathParameters['id'] ?? ''),
      ),
      GoRoute(name: 'cliente_entrada', path: '/cliente', builder: (context, state) => const ClienteEntradaTela()),
      GoRoute(
        name: 'cliente',
        path: '/cliente/:chave',
        builder: (context, state) => ClienteTela(chave: state.pathParameters['chave'] ?? ''),
      ),
      // Alias amigável para links compartilhados: /convite/<chave> abre o cliente.
      GoRoute(
        name: 'cliente_convite',
        path: '/convite/:chave',
        builder: (context, state) => ClienteTela(chave: extrairChaveWidget(state.pathParameters['chave'] ?? '') ?? ''),
      ),
    ],
  );
});
