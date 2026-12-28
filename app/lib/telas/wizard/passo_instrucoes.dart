import 'package:file_picker/file_picker.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../core/erros.dart';
import '../../estado/providers.dart';
import '../comuns.dart';

/// Passo 6 do wizard: Instruções (regras-limite + manual PDF até 10 MB).
class PassoInstrucoes extends ConsumerStatefulWidget {
  const PassoInstrucoes({
    super.key,
    required this.agenteId,
    required this.regrasLimite,
    required this.manualPdfNome,
    required this.onManualAlterado,
  });

  final String agenteId;
  final TextEditingController regrasLimite;
  final String manualPdfNome;
  final ValueChanged<String> onManualAlterado;

  @override
  ConsumerState<PassoInstrucoes> createState() => _PassoInstrucoesState();
}

class _PassoInstrucoesState extends ConsumerState<PassoInstrucoes> {
  static const _tamanhoMaximo = 10 * 1024 * 1024;

  bool _enviando = false;
  String? _erro;
  String? _sucesso;

  Future<void> _enviarPdf() async {
    if (_enviando) return;
    setState(() {
      _erro = null;
      _sucesso = null;
    });
    PlatformFile? arquivo;
    try {
      arquivo = await FilePicker.pickFile(
        type: FileType.custom,
        allowedExtensions: const ['pdf'],
      );
    } catch (_) {
      if (mounted) setState(() => _erro = 'Não foi possível abrir o seletor de arquivos.');
      return;
    }
    if (arquivo == null) return;
    final nomeArquivo = arquivo.name;
    try {
      final tamanho = await arquivo.length();
      if (tamanho != null && tamanho > _tamanhoMaximo) {
        if (mounted) setState(() => _erro = 'O PDF deve ter no máximo 10 MB.');
        return;
      }
      final bytes = await arquivo.readAsBytes();
      if (bytes.length > _tamanhoMaximo) {
        if (mounted) setState(() => _erro = 'O PDF deve ter no máximo 10 MB.');
        return;
      }
      if (!mounted) return;
      setState(() => _enviando = true);
      await ref.read(apiProvider).enviarManualPdf(widget.agenteId, nomeArquivo, bytes);
      widget.onManualAlterado(nomeArquivo);
      if (mounted) setState(() => _sucesso = 'Manual enviado: $nomeArquivo');
    } on ApiException catch (erro) {
      if (mounted) {
        setState(() => _erro = erro.campos.isNotEmpty ? erro.campos.values.join(' ') : erro.mensagemAmigavel);
      }
    } catch (_) {
      if (mounted) setState(() => _erro = 'Não foi possível enviar o PDF. Tente novamente.');
    } finally {
      if (mounted) setState(() => _enviando = false);
    }
  }

  Future<void> _removerPdf() async {
    final confirmado = await confirmar(
      context,
      titulo: 'Remover manual',
      mensagem: 'Remover o manual PDF do agente?',
      confirmarTexto: 'Remover',
      destrutivo: true,
    );
    if (!confirmado || !mounted) return;
    setState(() {
      _enviando = true;
      _erro = null;
      _sucesso = null;
    });
    try {
      await ref.read(apiProvider).removerManualPdf(widget.agenteId);
      widget.onManualAlterado('');
      if (mounted) setState(() => _sucesso = 'Manual removido.');
    } on ApiException catch (erro) {
      if (mounted) setState(() => _erro = erro.mensagemAmigavel);
    } catch (_) {
      if (mounted) setState(() => _erro = 'Não foi possível remover o manual. Tente novamente.');
    } finally {
      if (mounted) setState(() => _enviando = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final tema = Theme.of(context);
    final manual = widget.manualPdfNome;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        const TituloSecao('Instruções', subtitulo: 'Regras de comportamento e material de apoio do agente.'),
        if (_erro != null) AvisoErro(mensagem: _erro!),
        if (_sucesso != null) AvisoSucesso(mensagem: _sucesso!),
        CartaoApp(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text('Regras e limites', style: tema.textTheme.labelLarge),
              const SizedBox(height: 8),
              TextField(
                key: const Key('wizard-regras-limite'),
                controller: widget.regrasLimite,
                maxLines: 5,
                maxLength: 5000,
                decoration: const InputDecoration(
                  hintText: 'Ex.: Nunca prometa descontos. Encaminhe dúvidas de pagamento ao responsável.',
                  helperText: 'Orientações que o agente deve sempre respeitar.',
                ),
              ),
            ],
          ),
        ),
        const SizedBox(height: 4),
        CartaoApp(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text('Manual PDF (opcional)', style: tema.textTheme.labelLarge),
              const SizedBox(height: 6),
              Text(
                'Tabela de preços detalhada, políticas, perguntas frequentes. O texto do PDF é lido pelo agente (até 10 MB).',
                style: tema.textTheme.bodySmall?.copyWith(color: Colors.white70),
              ),
              const SizedBox(height: 12),
              if (manual.isNotEmpty)
                Row(
                  children: [
                    const Icon(Icons.picture_as_pdf_outlined, color: Color(0xFFF87171)),
                    const SizedBox(width: 8),
                    Expanded(child: Text(manual, maxLines: 2, overflow: TextOverflow.ellipsis)),
                    IconButton(
                      tooltip: 'Remover manual',
                      onPressed: _enviando ? null : _removerPdf,
                      icon: const Icon(Icons.delete_outline),
                    ),
                  ],
                ),
              const SizedBox(height: 8),
              OutlinedButton.icon(
                onPressed: _enviando ? null : _enviarPdf,
                icon: _enviando
                    ? const SizedBox(height: 16, width: 16, child: CircularProgressIndicator(strokeWidth: 2))
                    : const Icon(Icons.upload_file_outlined),
                label: Text(manual.isEmpty ? 'Enviar manual PDF' : 'Substituir manual PDF'),
              ),
            ],
          ),
        ),
      ],
    );
  }
}
