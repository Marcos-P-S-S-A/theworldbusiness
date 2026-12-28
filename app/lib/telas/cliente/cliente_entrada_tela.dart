import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../estado/providers.dart';
import '../../tema.dart';
import '../comuns.dart';

/// Extrai a chave do widget (64 caracteres hexadecimais) de um código, link ou
/// trecho de script de incorporação colado pelo cliente.
String? extrairChaveWidget(String texto) {
  final encontrado = RegExp(r'[0-9a-fA-F]{64}').firstMatch(texto);
  return encontrado?.group(0)?.toLowerCase();
}

/// Entrada da área do cliente: cola o convite (link/código do widget) e abre o atendimento.
class ClienteEntradaTela extends ConsumerStatefulWidget {
  const ClienteEntradaTela({super.key});

  @override
  ConsumerState<ClienteEntradaTela> createState() => _ClienteEntradaTelaState();
}

class _ClienteEntradaTelaState extends ConsumerState<ClienteEntradaTela> {
  static const _chaveUltimoConvite = 'cliente_ultimo_convite';

  final _controle = TextEditingController();
  String? _erro;
  bool _abrindo = false;

  @override
  void initState() {
    super.initState();
    Future.microtask(_preencherUltimo);
  }

  @override
  void dispose() {
    _controle.dispose();
    super.dispose();
  }

  Future<void> _preencherUltimo() async {
    try {
      final ultimo = await ref.read(armazenamentoProvider).ler(_chaveUltimoConvite);
      if (!mounted || ultimo == null || ultimo.isEmpty || _controle.text.isNotEmpty) return;
      _controle.text = ultimo;
    } catch (_) {
      // Sem problema: o cliente digita o convite manualmente.
    }
  }

  Future<void> _abrir() async {
    if (_abrindo) return;
    final chave = extrairChaveWidget(_controle.text);
    if (chave == null) {
      setState(() => _erro = 'Informe o código do convite (64 caracteres) ou cole o link recebido da empresa.');
      return;
    }
    setState(() {
      _erro = null;
      _abrindo = true;
    });
    try {
      await ref.read(armazenamentoProvider).gravar(_chaveUltimoConvite, chave);
    } catch (_) {
      // Persistência é opcional.
    }
    if (!mounted) return;
    setState(() => _abrindo = false);
    await context.push('/cliente/$chave');
  }

  @override
  Widget build(BuildContext context) {
    final tema = Theme.of(context);
    return Scaffold(
      appBar: AppBar(title: const Text('Área do cliente')),
      body: SafeArea(
        child: Center(
          child: SingleChildScrollView(
            padding: const EdgeInsets.all(24),
            child: ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 480),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  const Icon(Icons.support_agent, size: 56, color: corMarca),
                  const SizedBox(height: 12),
                  Text(
                    'Fale com a gente',
                    textAlign: TextAlign.center,
                    style: tema.textTheme.headlineSmall?.copyWith(fontWeight: FontWeight.w700),
                  ),
                  const SizedBox(height: 8),
                  Text(
                    'Cole o link ou o código de convite que você recebeu da empresa para ver o catálogo, conversar com o atendimento e agendar um horário.',
                    textAlign: TextAlign.center,
                    style: tema.textTheme.bodyMedium?.copyWith(color: Colors.white70),
                  ),
                  const SizedBox(height: 24),
                  if (_erro != null) AvisoErro(mensagem: _erro!),
                  TextField(
                    key: const Key('cliente-convite'),
                    controller: _controle,
                    minLines: 2,
                    maxLines: 4,
                    keyboardType: TextInputType.url,
                    autocorrect: false,
                    decoration: const InputDecoration(
                      labelText: 'Link ou código do convite',
                      hintText: 'https://... ou código de 64 caracteres',
                      prefixIcon: Icon(Icons.link),
                      alignLabelWithHint: true,
                    ),
                    onChanged: (_) {
                      if (_erro != null) setState(() => _erro = null);
                    },
                  ),
                  const SizedBox(height: 16),
                  FilledButton.icon(
                    key: const Key('cliente-abrir'),
                    onPressed: _abrindo ? null : _abrir,
                    icon: _abrindo
                        ? const SizedBox(height: 18, width: 18, child: CircularProgressIndicator(strokeWidth: 2))
                        : const Icon(Icons.arrow_forward),
                    label: const Text('Abrir atendimento'),
                  ),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }
}
