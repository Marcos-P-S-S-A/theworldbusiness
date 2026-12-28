import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../core/erros.dart';
import '../estado/providers.dart';
import 'comuns.dart';

/// Decide o destino inicial: login, cadastro da empresa ou painel.
class PortaoTela extends ConsumerWidget {
  const PortaoTela({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final sessao = ref.watch(sessaoProvider);
    if (sessao.inicializando) return const TelaCarregando(mensagem: 'Carregando...');
    if (!sessao.autenticado) return const Redirecionar(para: '/login');

    final empresa = ref.watch(empresaProvider);
    return empresa.when(
      loading: () => const TelaCarregando(mensagem: 'Carregando sua empresa...'),
      error: (erro, _) => TelaErro(
        mensagem: mensagemDeErro(erro),
        onTentarNovamente: () => ref.invalidate(empresaProvider),
      ),
      data: (empresaAtual) => Redirecionar(para: empresaAtual == null ? '/empresa' : '/painel'),
    );
  }
}
