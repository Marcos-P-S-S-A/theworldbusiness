import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:material_ui/material_ui.dart';

import 'core/armazenamento.dart';
import 'estado/providers.dart';
import 'rotas.dart';
import 'tema.dart';

Future<void> main() async {
  WidgetsFlutterBinding.ensureInitialized();
  final armazenamento = await ArmazenamentoPreferencias.abrir();
  runApp(TheWorldBusinessApp(armazenamento: armazenamento));
}

/// Aplicativo TheWorldBusiness (empresário: cadastro/login, wizard e painel).
class TheWorldBusinessApp extends StatelessWidget {
  const TheWorldBusinessApp({super.key, required this.armazenamento, this.overrides = const []});

  final Armazenamento armazenamento;

  /// Sobrescritas extras de providers (usadas nos testes para injetar o HTTP falso).
  final List<Override> overrides;

  @override
  Widget build(BuildContext context) {
    return ProviderScope(
      overrides: [armazenamentoProvider.overrideWithValue(armazenamento), ...overrides],
      child: const _Aplicativo(),
    );
  }
}

class _Aplicativo extends ConsumerWidget {
  const _Aplicativo();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final roteador = ref.watch(roteadorProvider);
    return MaterialApp.router(
      title: 'TheWorldBusiness',
      debugShowCheckedModeBanner: false,
      theme: construirTema(),
      routerConfig: roteador,
    );
  }
}
