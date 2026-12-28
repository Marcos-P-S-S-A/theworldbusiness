import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../tema.dart';

/// Redireciona para [para] assim que o frame atual terminar.
class Redirecionar extends StatefulWidget {
  const Redirecionar({super.key, required this.para});

  final String para;

  @override
  State<Redirecionar> createState() => _RedirecionarState();
}

class _RedirecionarState extends State<Redirecionar> {
  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (!mounted) return;
      // Se outra navegação (ex.: deep link) já substituiu esta rota, não redireciona.
      final rota = ModalRoute.of(context);
      if (rota != null && !rota.isCurrent) return;
      context.go(widget.para);
    });
  }

  @override
  Widget build(BuildContext context) => const TelaCarregando();
}

/// Tela de carregamento com a marca.
class TelaCarregando extends StatelessWidget {
  const TelaCarregando({super.key, this.mensagem});

  final String? mensagem;

  @override
  Widget build(BuildContext context) {
    final tema = Theme.of(context);
    return Scaffold(
      body: Center(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            Text('TheWorldBusiness', style: tema.textTheme.headlineSmall?.copyWith(fontWeight: FontWeight.w700)),
            const SizedBox(height: 20),
            const CircularProgressIndicator(),
            if (mensagem != null) ...[
              const SizedBox(height: 16),
              Text(mensagem!, style: tema.textTheme.bodyMedium),
            ],
          ],
        ),
      ),
    );
  }
}

/// Tela de erro com botão de tentar novamente.
class TelaErro extends StatelessWidget {
  const TelaErro({super.key, required this.mensagem, this.onTentarNovamente, this.titulo = 'Não foi possível carregar'});

  final String mensagem;
  final VoidCallback? onTentarNovamente;
  final String titulo;

  @override
  Widget build(BuildContext context) {
    final tema = Theme.of(context);
    return Scaffold(
      appBar: AppBar(title: Text(titulo)),
      body: Center(
        child: Padding(
          padding: const EdgeInsets.all(24),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              const Icon(Icons.error_outline, size: 48, color: corPerigo),
              const SizedBox(height: 12),
              Text(mensagem, textAlign: TextAlign.center, style: tema.textTheme.bodyLarge),
              if (onTentarNovamente != null) ...[
                const SizedBox(height: 16),
                FilledButton.icon(
                  onPressed: onTentarNovamente,
                  icon: const Icon(Icons.refresh),
                  label: const Text('Tentar novamente'),
                ),
              ],
            ],
          ),
        ),
      ),
    );
  }
}

/// Faixa de aviso de erro (validação ou servidor).
class AvisoErro extends StatelessWidget {
  const AvisoErro({super.key, required this.mensagem});

  final String mensagem;

  @override
  Widget build(BuildContext context) {
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.all(12),
      margin: const EdgeInsets.only(bottom: 12),
      decoration: BoxDecoration(
        color: corPerigo.withValues(alpha: 0.12),
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: corPerigo.withValues(alpha: 0.5)),
      ),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          const Icon(Icons.warning_amber_rounded, color: corPerigo, size: 20),
          const SizedBox(width: 8),
          Expanded(child: Text(mensagem, style: const TextStyle(color: Color(0xFFFCA5A5)))),
        ],
      ),
    );
  }
}

/// Faixa de sucesso.
class AvisoSucesso extends StatelessWidget {
  const AvisoSucesso({super.key, required this.mensagem});

  final String mensagem;

  @override
  Widget build(BuildContext context) {
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.all(12),
      margin: const EdgeInsets.only(bottom: 12),
      decoration: BoxDecoration(
        color: corSucesso.withValues(alpha: 0.12),
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: corSucesso.withValues(alpha: 0.5)),
      ),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          const Icon(Icons.check_circle_outline, color: corSucesso, size: 20),
          const SizedBox(width: 8),
          Expanded(child: Text(mensagem, style: const TextStyle(color: Color(0xFF86EFAC)))),
        ],
      ),
    );
  }
}

/// Etiqueta colorida de status (agente, assinatura, canal).
class ChipStatus extends StatelessWidget {
  const ChipStatus({super.key, required this.rotulo, required this.cor});

  final String rotulo;
  final Color cor;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 4),
      decoration: BoxDecoration(
        color: cor.withValues(alpha: 0.16),
        borderRadius: BorderRadius.circular(999),
        border: Border.all(color: cor.withValues(alpha: 0.6)),
      ),
      child: Text(
        rotulo,
        style: TextStyle(color: cor, fontSize: 12, fontWeight: FontWeight.w600),
      ),
    );
  }
}

/// Cartão padrão do app.
class CartaoApp extends StatelessWidget {
  const CartaoApp({super.key, required this.child, this.margem = const EdgeInsets.only(bottom: 12), this.padding = const EdgeInsets.all(16)});

  final Widget child;
  final EdgeInsetsGeometry margem;
  final EdgeInsetsGeometry padding;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: margem,
      child: Material(
        color: corCartao,
        shape: RoundedRectangleBorder(
          borderRadius: BorderRadius.circular(14),
          side: const BorderSide(color: Colors.white10),
        ),
        clipBehavior: Clip.antiAlias,
        child: Padding(padding: padding, child: child),
      ),
    );
  }
}

/// Título de seção.
class TituloSecao extends StatelessWidget {
  const TituloSecao(this.texto, {super.key, this.subtitulo});

  final String texto;
  final String? subtitulo;

  @override
  Widget build(BuildContext context) {
    final tema = Theme.of(context);
    return Padding(
      padding: const EdgeInsets.only(bottom: 10),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(texto, style: tema.textTheme.titleMedium?.copyWith(fontWeight: FontWeight.w700)),
          if (subtitulo != null) ...[
            const SizedBox(height: 2),
            Text(subtitulo!, style: tema.textTheme.bodySmall?.copyWith(color: Colors.white70)),
          ],
        ],
      ),
    );
  }
}

/// Mostra uma mensagem rápida (SnackBar) na parte inferior da tela.
void mostrarMensagem(BuildContext context, String mensagem, {bool erro = false}) {
  final mensageiro = ScaffoldMessenger.maybeOf(context);
  if (mensageiro == null) return;
  mensageiro.hideCurrentSnackBar();
  mensageiro.showSnackBar(
    SnackBar(
      content: Text(mensagem),
      backgroundColor: erro ? const Color(0xFF7F1D1D) : null,
      behavior: SnackBarBehavior.floating,
    ),
  );
}

/// Diálogo de confirmação (Sim/Não).
Future<bool> confirmar(BuildContext context, {required String titulo, required String mensagem, String confirmarTexto = 'Confirmar', bool destrutivo = false}) async {
  final resposta = await showDialog<bool>(
    context: context,
    builder: (contexto) => AlertDialog(
      title: Text(titulo),
      content: Text(mensagem),
      actions: [
        TextButton(onPressed: () => Navigator.of(contexto).pop(false), child: const Text('Cancelar')),
        FilledButton(
          style: destrutivo ? FilledButton.styleFrom(backgroundColor: corPerigo) : null,
          onPressed: () => Navigator.of(contexto).pop(true),
          child: Text(confirmarTexto),
        ),
      ],
    ),
  );
  return resposta == true;
}
