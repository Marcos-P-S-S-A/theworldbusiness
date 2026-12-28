import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../core/erros.dart';
import '../../estado/providers.dart';
import '../comuns.dart';
import '../empresa/empresa_tela.dart';

/// Passo 1 do wizard: dados do negócio (empresa).
class PassoNegocio extends ConsumerWidget {
  const PassoNegocio({super.key, required this.chaveFormulario});

  final GlobalKey<FormularioEmpresaEstado> chaveFormulario;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final empresa = ref.watch(empresaProvider);
    return empresa.when(
      loading: () => const Padding(
        padding: EdgeInsets.symmetric(vertical: 32),
        child: Center(child: CircularProgressIndicator()),
      ),
      error: (erro, _) => Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          AvisoErro(mensagem: mensagemDeErro(erro)),
          OutlinedButton.icon(
            onPressed: () => ref.invalidate(empresaProvider),
            icon: const Icon(Icons.refresh),
            label: const Text('Tentar novamente'),
          ),
        ],
      ),
      data: (atual) => Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          const TituloSecao(
            'Seu negócio',
            subtitulo: 'O agente usa esses dados como contexto no atendimento.',
          ),
          FormularioEmpresa(
            key: chaveFormulario,
            empresaInicial: atual,
            mostrarBotao: false,
          ),
        ],
      ),
    );
  }
}
