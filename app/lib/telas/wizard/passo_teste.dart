import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../core/erros.dart';
import '../../core/telemetria.dart';
import '../../estado/providers.dart';
import '../../tema.dart';
import '../comuns.dart';

class _MensagemTeste {
  const _MensagemTeste(this.autor, this.texto);

  final String autor; // 'cliente' | 'agente'
  final String texto;
}

/// Passo 8 do wizard: chat de teste com o motor do agente.
class PassoTeste extends ConsumerStatefulWidget {
  const PassoTeste({super.key, required this.agenteId, required this.nomeAgente});

  final String agenteId;
  final String nomeAgente;

  @override
  ConsumerState<PassoTeste> createState() => _PassoTesteState();
}

class _PassoTesteState extends ConsumerState<PassoTeste> {
  final _mensagens = <_MensagemTeste>[];
  final _controle = TextEditingController();
  final _rolagem = ScrollController();
  bool _carregandoSaudacao = true;
  bool _enviando = false;
  String? _erro;

  @override
  void initState() {
    super.initState();
    Future.microtask(_carregarSaudacao);
  }

  @override
  void dispose() {
    _controle.dispose();
    _rolagem.dispose();
    super.dispose();
  }

  void _rolarParaFim() {
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (!mounted || !_rolagem.hasClients) return;
      _rolagem.animateTo(
        _rolagem.position.maxScrollExtent,
        duration: const Duration(milliseconds: 220),
        curve: Curves.easeOut,
      );
    });
  }

  Future<void> _carregarSaudacao() async {
    setState(() {
      _carregandoSaudacao = true;
      _erro = null;
    });
    try {
      final saudacao = await ref.read(apiProvider).testarAgente(widget.agenteId, '');
      if (!mounted) return;
      setState(() {
        if (saudacao.trim().isNotEmpty) _mensagens.add(_MensagemTeste('agente', saudacao.trim()));
      });
    } on ApiException catch (erro) {
      if (mounted) setState(() => _erro = erro.mensagemAmigavel);
    } catch (_) {
      if (mounted) setState(() => _erro = 'Não foi possível iniciar o teste agora. Tente novamente.');
    } finally {
      if (mounted) setState(() => _carregandoSaudacao = false);
      _rolarParaFim();
    }
  }

  Future<void> _enviar() async {
    final texto = _controle.text.trim();
    if (texto.isEmpty || _enviando) return;
    FocusScope.of(context).unfocus();
    setState(() {
      _mensagens.add(_MensagemTeste('cliente', texto));
      _controle.clear();
      _enviando = true;
      _erro = null;
    });
    _rolarParaFim();
    try {
      final resposta = await ref.read(apiProvider).testarAgente(widget.agenteId, texto);
      if (!mounted) return;
      setState(() {
        _mensagens.add(_MensagemTeste('agente', resposta.trim().isEmpty ? '(resposta vazia)' : resposta.trim()));
      });
      ref.read(telemetriaProvider).registrarEvento(Eventos.mensagemTeste);
    } on ApiException catch (erro) {
      if (mounted) setState(() => _erro = erro.mensagemAmigavel);
    } catch (_) {
      if (mounted) setState(() => _erro = 'Não foi possível enviar a mensagem. Tente novamente.');
    } finally {
      if (mounted) setState(() => _enviando = false);
      _rolarParaFim();
    }
  }

  @override
  Widget build(BuildContext context) {
    final tema = Theme.of(context);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        const Padding(
          padding: EdgeInsets.only(top: 12, bottom: 8),
          child: TituloSecao(
            'Teste do agente',
            subtitulo: 'Converse como um cliente. O texto do manual e do catálogo já valem aqui.',
          ),
        ),
        if (_erro != null) AvisoErro(mensagem: _erro!),
        Expanded(
          child: Container(
            decoration: BoxDecoration(
              color: corCartao,
              borderRadius: BorderRadius.circular(14),
              border: Border.all(color: Colors.white10),
            ),
            child: _carregandoSaudacao && _mensagens.isEmpty
                ? const Center(child: CircularProgressIndicator())
                : _mensagens.isEmpty
                    ? Center(
                        child: Padding(
                          padding: const EdgeInsets.all(20),
                          child: Text(
                            'Envie uma mensagem para testar. Ex.: "Quais serviços vocês têm?"',
                            textAlign: TextAlign.center,
                            style: tema.textTheme.bodyMedium?.copyWith(color: Colors.white70),
                          ),
                        ),
                      )
                    : ListView.builder(
                        controller: _rolagem,
                        padding: const EdgeInsets.all(12),
                        itemCount: _mensagens.length + (_enviando ? 1 : 0),
                        itemBuilder: (contexto, indice) {
                          if (indice >= _mensagens.length) {
                            return const Align(
                              alignment: Alignment.centerLeft,
                              child: Padding(
                                padding: EdgeInsets.all(8),
                                child: SizedBox(height: 18, width: 18, child: CircularProgressIndicator(strokeWidth: 2)),
                              ),
                            );
                          }
                          final mensagem = _mensagens[indice];
                          final doAgente = mensagem.autor == 'agente';
                          return Align(
                            alignment: doAgente ? Alignment.centerLeft : Alignment.centerRight,
                            child: Container(
                              margin: const EdgeInsets.symmetric(vertical: 4),
                              padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 9),
                              constraints: BoxConstraints(maxWidth: MediaQuery.of(contexto).size.width * 0.78),
                              decoration: BoxDecoration(
                                color: doAgente ? const Color(0xFF1E293B) : corMarca,
                                borderRadius: BorderRadius.only(
                                  topLeft: const Radius.circular(12),
                                  topRight: const Radius.circular(12),
                                  bottomLeft: Radius.circular(doAgente ? 4 : 12),
                                  bottomRight: Radius.circular(doAgente ? 12 : 4),
                                ),
                              ),
                              child: Text(mensagem.texto),
                            ),
                          );
                        },
                      ),
          ),
        ),
        const SizedBox(height: 10),
        Row(
          crossAxisAlignment: CrossAxisAlignment.end,
          children: [
            Expanded(
              child: TextField(
                key: const Key('teste-mensagem'),
                controller: _controle,
                minLines: 1,
                maxLines: 4,
                textInputAction: TextInputAction.send,
                onSubmitted: (_) => _enviar(),
                decoration: const InputDecoration(hintText: 'Escreva como um cliente...'),
              ),
            ),
            const SizedBox(width: 8),
            IconButton.filled(
              key: const Key('teste-enviar'),
              tooltip: 'Enviar',
              onPressed: _enviando ? null : _enviar,
              icon: const Icon(Icons.send),
            ),
          ],
        ),
        const SizedBox(height: 8),
      ],
    );
  }
}
