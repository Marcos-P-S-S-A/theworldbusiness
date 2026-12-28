import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import 'core/links_profundos.dart';
import 'telas/auth/login_tela.dart';
import 'telas/auth/registro_tela.dart';
import 'telas/cliente/cliente_entrada_tela.dart';
import 'telas/cliente/cliente_tela.dart';
import 'telas/empresa/empresa_tela.dart';
import 'telas/painel/painel_tela.dart';
import 'telas/portao_tela.dart';
import 'telas/wizard/wizard_tela.dart';

/// Rotas do aplicativo (go_router).
final roteadorProvider = Provider<GoRouter>((ref) {
  return GoRouter(
    initialLocation: '/',
    routes: [
      GoRoute(path: '/', builder: (context, state) => const PortaoTela()),
      GoRoute(path: '/login', builder: (context, state) => const LoginTela()),
      GoRoute(path: '/registro', builder: (context, state) => const RegistroTela()),
      GoRoute(path: '/empresa', builder: (context, state) => const EmpresaTela()),
      GoRoute(path: '/painel', builder: (context, state) => const PainelTela()),
      GoRoute(
        path: '/agentes/:id/wizard',
        builder: (context, state) => WizardTela(agenteId: state.pathParameters['id'] ?? ''),
      ),
      GoRoute(path: '/cliente', builder: (context, state) => const ClienteEntradaTela()),
      GoRoute(
        path: '/cliente/:chave',
        builder: (context, state) => ClienteTela(chave: state.pathParameters['chave'] ?? ''),
      ),
      // Alias amigável para links compartilhados: /convite/<chave> abre o cliente.
      GoRoute(
        path: '/convite/:chave',
        builder: (context, state) => ClienteTela(chave: extrairChaveWidget(state.pathParameters['chave'] ?? '') ?? ''),
      ),
    ],
  );
});
