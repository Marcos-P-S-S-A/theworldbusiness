import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../core/erros.dart';
import '../../core/modelos.dart';
import '../../core/rotulos.dart';
import '../../core/telemetria.dart';
import '../../estado/providers.dart';
import '../../tema.dart';
import '../comuns.dart';

/// Passo 9 do wizard: ativar (publicação, assinatura PIX e canais).
class PassoAtivar extends ConsumerStatefulWidget {
  const PassoAtivar({super.key, required this.agenteId});

  final String agenteId;

  @override
  ConsumerState<PassoAtivar> createState() => _PassoAtivarState();
}

class _PassoAtivarState extends ConsumerState<PassoAtivar> {
  String? _ocupado;
  String? _erroAcao;
  PixCobranca? _pixLocal;
  int? _valorLocal;
  String? _urlMeta;

  void _copiar(String texto, String mensagem) {
    Clipboard.setData(ClipboardData(text: texto));
    mostrarMensagem(context, mensagem);
  }

  Future<void> _executar(String chave, Future<void> Function() acao) async {
    if (_ocupado != null) return;
    setState(() {
      _ocupado = chave;
      _erroAcao = null;
    });
    try {
      await acao();
    } on ApiException catch (erro) {
      if (mounted) setState(() => _erroAcao = erro.mensagemAmigavel);
    } catch (_) {
      if (mounted) setState(() => _erroAcao = 'Não foi possível concluir a ação. Tente novamente.');
    } finally {
      if (mounted) setState(() => _ocupado = null);
    }
  }

  Future<void> _alternarPublicacao(bool publicar) {
    return _executar(publicar ? 'publicar' : 'despublicar', () async {
      final api = ref.read(apiProvider);
      if (publicar) {
        await api.publicarAgente(widget.agenteId);
      } else {
        await api.despublicarAgente(widget.agenteId);
      }
      ref.invalidate(agenteProvider(widget.agenteId));
      ref.invalidate(agentesProvider);
      ref.read(telemetriaProvider).registrarEvento(
        publicar ? Eventos.publicarAgente : Eventos.despublicarAgente,
        {'origem': 'ativar'},
      );
      if (mounted) {
        mostrarMensagem(context, publicar ? 'Agente publicado! Ele já atende nos canais conectados e no widget.' : 'Agente despublicado.');
      }
    });
  }

  Future<void> _iniciarAssinatura(String plano) {
    return _executar('assinar-$plano', () async {
      final resultado = await ref.read(apiProvider).iniciarAssinatura(widget.agenteId, plano);
      if (!mounted) return;
      setState(() {
        _pixLocal = resultado.pix;
        _valorLocal = resultado.pagamento.valorCentavos;
      });
      ref.invalidate(assinaturaProvider(widget.agenteId));
      ref.invalidate(agentesProvider);
      final planoEvento = resultado.pagamento.planoAlvo.isNotEmpty ? resultado.pagamento.planoAlvo : resultado.assinatura.plano;
      ref.read(telemetriaProvider).registrarEvento(Eventos.iniciarAssinatura, {
        'plano': planoEvento,
        'tipo': resultado.pagamento.tipo,
      });
      if (resultado.pix == null) {
        mostrarMensagem(context, 'Solicitação registrada. Acompanhe o status da assinatura.');
      }
    });
  }

  Future<void> _cancelarAssinatura(Assinatura assinatura) async {
    final confirmado = await confirmar(
      context,
      titulo: 'Cancelar assinatura',
      mensagem: 'Cancelar a assinatura do plano ${rotulosPlanos[assinatura.plano] ?? assinatura.plano}? O agente publicado será suspenso até uma nova contratação.',
      confirmarTexto: 'Cancelar assinatura',
      destrutivo: true,
    );
    if (!confirmado || !mounted) return;
    await _executar('cancelar', () async {
      await ref.read(apiProvider).cancelarAssinatura(assinatura.id);
      if (!mounted) return;
      setState(() {
        _pixLocal = null;
        _valorLocal = null;
      });
      ref.invalidate(assinaturaProvider(widget.agenteId));
      ref.invalidate(agenteProvider(widget.agenteId));
      ref.invalidate(agentesProvider);
      ref.read(telemetriaProvider).registrarEvento(Eventos.cancelarAssinatura, {'plano': assinatura.plano});
      if (mounted) mostrarMensagem(context, 'Assinatura cancelada.');
    });
  }

  Future<void> _atualizarStatusAssinatura() async {
    setState(() {
      _pixLocal = null;
      _valorLocal = null;
      _erroAcao = null;
    });
    ref.invalidate(assinaturaProvider(widget.agenteId));
    ref.invalidate(agenteProvider(widget.agenteId));
    ref.invalidate(agentesProvider);
    try {
      await ref.read(assinaturaProvider(widget.agenteId).future);
    } catch (_) {
      // O erro aparece na própria seção.
    }
    if (!mounted) return;
    final atual = ref.read(assinaturaProvider(widget.agenteId)).value;
    mostrarMensagem(context, atual?.ativa == true ? 'Assinatura ativa!' : 'Status atualizado.');
  }

  Future<void> _conectarMeta() {
    return _executar('meta', () async {
      final url = await ref.read(apiProvider).iniciarMeta(widget.agenteId);
      ref.read(telemetriaProvider).registrarEvento(Eventos.conectarMeta);
      if (mounted) setState(() => _urlMeta = url);
    });
  }

  Future<void> _desconectarCanal(Canal canal) async {
    final confirmado = await confirmar(
      context,
      titulo: 'Desconectar canal',
      mensagem: 'Desconectar ${rotulosCanais[canal.tipo] ?? canal.tipo} do agente?',
      confirmarTexto: 'Desconectar',
      destrutivo: true,
    );
    if (!confirmado || !mounted) return;
    await _executar('canal-${canal.id}', () async {
      await ref.read(apiProvider).excluirCanal(canal.id);
      ref.invalidate(canaisProvider(widget.agenteId));
      if (mounted) mostrarMensagem(context, 'Canal desconectado.');
    });
  }

  Future<void> _atualizarCanais() async {
    ref.invalidate(canaisProvider(widget.agenteId));
    try {
      await ref.read(canaisProvider(widget.agenteId).future);
    } catch (_) {
      // O erro aparece na própria seção.
    }
  }

  PixCobranca? _pixDoPendente(Assinatura? assinatura) {
    final pendente = assinatura?.pagamentoPendente;
    if (pendente == null) return null;
    if (pendente.formaPagamento != 'pix' || pendente.copiaECola.isEmpty) return null;
    return PixCobranca(txid: pendente.txid, copiaECola: pendente.copiaECola, expiraEm: pendente.expiraEm);
  }

  @override
  Widget build(BuildContext context) {
    final agente = ref.watch(agenteProvider(widget.agenteId));
    final assinatura = ref.watch(assinaturaProvider(widget.agenteId));
    final planos = ref.watch(planosProvider);
    final canais = ref.watch(canaisProvider(widget.agenteId));
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        const TituloSecao('Ativar', subtitulo: 'Assinatura, publicação e canais de atendimento.'),
        if (_erroAcao != null) AvisoErro(mensagem: _erroAcao!),
        _secaoPublicacao(agente),
        const SizedBox(height: 4),
        _secaoAssinatura(assinatura, planos),
        const SizedBox(height: 4),
        _secaoCanais(canais),
      ],
    );
  }

  // -------------------------------------------------------------------------
  // Publicação
  // -------------------------------------------------------------------------

  Widget _secaoPublicacao(AsyncValue<Agente> agente) {
    return agente.when(
      loading: () => const CartaoApp(
        child: Center(
          child: Padding(
            padding: EdgeInsets.symmetric(vertical: 12),
            child: SizedBox(height: 20, width: 20, child: CircularProgressIndicator(strokeWidth: 2)),
          ),
        ),
      ),
      error: (erro, _) => CartaoApp(child: AvisoErro(mensagem: mensagemDeErro(erro))),
      data: (atual) {
        final ocupado = _ocupado == 'publicar' || _ocupado == 'despublicar';
        final descricao = switch (atual.status) {
          'publicado' => 'O agente está publicado e atende nos canais conectados e no widget do site.',
          'suspenso' => 'O agente está suspenso porque a assinatura venceu ou foi cancelada. Regularize a assinatura e publique novamente.',
          _ => 'O agente está em rascunho. Publique para começar a atender (exige assinatura ativa).',
        };
        return CartaoApp(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                children: [
                  const Expanded(child: Text('Publicação', style: TextStyle(fontWeight: FontWeight.w700))),
                  ChipStatus(rotulo: rotulosStatusAgente[atual.status] ?? atual.status, cor: corStatusAgente(atual.status)),
                ],
              ),
              const SizedBox(height: 6),
              Text(descricao, style: const TextStyle(color: Colors.white70)),
              const SizedBox(height: 12),
              if (atual.publicado)
                OutlinedButton.icon(
                  onPressed: ocupado ? null : () => _alternarPublicacao(false),
                  icon: ocupado
                      ? const SizedBox(height: 16, width: 16, child: CircularProgressIndicator(strokeWidth: 2))
                      : const Icon(Icons.pause_circle_outline),
                  label: const Text('Despublicar'),
                )
              else
                FilledButton.icon(
                  key: const Key('ativar-publicar'),
                  onPressed: ocupado ? null : () => _alternarPublicacao(true),
                  icon: ocupado
                      ? const SizedBox(height: 16, width: 16, child: CircularProgressIndicator(strokeWidth: 2))
                      : const Icon(Icons.public),
                  label: const Text('Publicar agente'),
                ),
            ],
          ),
        );
      },
    );
  }

  // -------------------------------------------------------------------------
  // Assinatura
  // -------------------------------------------------------------------------

  Widget _secaoAssinatura(AsyncValue<Assinatura?> assinaturaAsync, AsyncValue<List<Plano>> planosAsync) {
    final assinatura = assinaturaAsync.value;
    final planos = planosAsync.value ?? const <Plano>[];
    final pix = _pixLocal ?? _pixDoPendente(assinatura);
    final valorPix = _valorLocal ?? assinatura?.pagamentoPendente?.valorCentavos;
    final atualizando = _ocupado == 'cancelar' || (_ocupado?.startsWith('assinar-') ?? false);

    return CartaoApp(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              const Expanded(child: Text('Assinatura', style: TextStyle(fontWeight: FontWeight.w700))),
              if (assinatura != null)
                ChipStatus(
                  rotulo: rotulosStatusAssinatura[assinatura.status] ?? assinatura.status,
                  cor: corStatusAssinatura(assinatura.status),
                ),
            ],
          ),
          const SizedBox(height: 6),
          if (assinaturaAsync.hasError && !assinaturaAsync.hasValue)
            AvisoErro(mensagem: mensagemDeErro(assinaturaAsync.error!))
          else if (assinaturaAsync.isLoading && !assinaturaAsync.hasValue)
            const Padding(
              padding: EdgeInsets.symmetric(vertical: 12),
              child: Center(child: SizedBox(height: 20, width: 20, child: CircularProgressIndicator(strokeWidth: 2))),
            )
          else ...[
            if (assinatura == null)
              const Text('Nenhuma assinatura ainda. Escolha um plano para liberar a publicação e o atendimento.', style: TextStyle(color: Colors.white70))
            else
              Text(
                'Plano ${rotulosPlanos[assinatura.plano] ?? assinatura.plano}${assinatura.ativa && assinatura.fimEm != null ? ' · válida até ${formatarData(assinatura.fimEm)}' : ''}',
                style: const TextStyle(color: Colors.white70),
              ),
            if (assinatura != null && assinatura.ativa && assinatura.pagamentoPendente != null && assinatura.pagamentoPendente!.tipo == 'renovacao')
              Padding(
                padding: const EdgeInsets.only(top: 4),
                child: Text(
                  'A renovação vence em ${formatarData(assinatura.fimEm)}. Pague o PIX abaixo para manter o atendimento.',
                  style: const TextStyle(color: corAviso),
                ),
              ),
            const SizedBox(height: 10),
            if (pix != null) _caixaPix(pix, valorPix),
            if (pix == null && (assinatura == null || !assinatura.ativa)) _cartoesPlanos(planos),
            if (pix == null && assinatura != null && assinatura.ativa && assinatura.plano == 'mensal') _cartaoUpgrade(),
            if (assinatura != null && assinatura.ativa && assinatura.plano == 'anual')
              const Text('Plano anual ativo.', style: TextStyle(color: Colors.white70)),
            const SizedBox(height: 4),
            Row(
              children: [
                TextButton.icon(
                  key: const Key('ativar-atualizar-status'),
                  onPressed: _ocupado == null ? _atualizarStatusAssinatura : null,
                  icon: const Icon(Icons.refresh, size: 18),
                  label: const Text('Atualizar status'),
                ),
                const Spacer(),
                if (assinatura != null && (assinatura.ativa || assinatura.status == 'pendente'))
                  TextButton(
                    onPressed: atualizando ? null : () => _cancelarAssinatura(assinatura),
                    child: const Text('Cancelar assinatura', style: TextStyle(color: corPerigo)),
                  ),
              ],
            ),
          ],
        ],
      ),
    );
  }

  Widget _caixaPix(PixCobranca pix, int? valorCentavos) {
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.all(12),
      margin: const EdgeInsets.only(bottom: 10),
      decoration: BoxDecoration(
        color: corMarca.withValues(alpha: 0.08),
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: corMarca.withValues(alpha: 0.5)),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            valorCentavos != null && valorCentavos > 0 ? 'Pague com PIX — ${formatarReais(valorCentavos)}' : 'Pague com PIX',
            style: const TextStyle(fontWeight: FontWeight.w700),
          ),
          const SizedBox(height: 4),
          Text(
            'Copie o código abaixo e pague no app do seu banco.'
            '${pix.expiraEm != null ? ' O código expira em ${formatarDataHora(pix.expiraEm)}.' : ''}'
            ' Depois toque em "Atualizar status".',
            style: const TextStyle(color: Colors.white70, fontSize: 12),
          ),
          const SizedBox(height: 8),
          Container(
            width: double.infinity,
            padding: const EdgeInsets.all(10),
            decoration: BoxDecoration(color: Colors.black26, borderRadius: BorderRadius.circular(8)),
            child: SelectableText(pix.copiaECola, style: const TextStyle(fontFamily: 'monospace', fontSize: 12)),
          ),
          const SizedBox(height: 8),
          FilledButton.icon(
            onPressed: () => _copiar(pix.copiaECola, 'Código PIX copiado!'),
            icon: const Icon(Icons.copy, size: 18),
            label: const Text('Copiar código PIX'),
          ),
        ],
      ),
    );
  }

  Widget _cartoesPlanos(List<Plano> planos) {
    if (planos.isEmpty) {
      return const Text('Os planos não estão disponíveis no momento. Tente atualizar o status.', style: TextStyle(color: Colors.white70));
    }
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        for (final plano in planos)
          Container(
            margin: const EdgeInsets.only(bottom: 10),
            padding: const EdgeInsets.all(12),
            decoration: BoxDecoration(
              color: Colors.white.withValues(alpha: 0.04),
              borderRadius: BorderRadius.circular(10),
              border: Border.all(color: Colors.white10),
            ),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  children: [
                    Expanded(
                      child: Text('Plano ${rotulosPlanos[plano.codigo] ?? plano.codigo}', style: const TextStyle(fontWeight: FontWeight.w700)),
                    ),
                    Text(
                      plano.codigo == 'anual'
                          ? '${formatarReais(plano.precoCentavos ~/ plano.periodicidadeMeses)}/mês'
                          : '${formatarReais(plano.precoCentavos)}/mês',
                      style: const TextStyle(fontWeight: FontWeight.w700, color: Color(0xFF93C5FD)),
                    ),
                  ],
                ),
                const SizedBox(height: 4),
                Text(
                  plano.codigo == 'anual'
                      ? 'Pago pelo ano inteiro: ${formatarReais(plano.precoCentavos)} por 12 meses.'
                      : 'Cobrado mês a mês.',
                  style: const TextStyle(color: Colors.white70, fontSize: 12),
                ),
                const SizedBox(height: 8),
                OutlinedButton.icon(
                  key: Key('ativar-plano-${plano.codigo}'),
                  onPressed: _ocupado == null ? () => _iniciarAssinatura(plano.codigo) : null,
                  icon: _ocupado == 'assinar-${plano.codigo}'
                      ? const SizedBox(height: 16, width: 16, child: CircularProgressIndicator(strokeWidth: 2))
                      : const Icon(Icons.pix, size: 18),
                  label: const Text('Pagar com PIX'),
                ),
              ],
            ),
          ),
      ],
    );
  }

  Widget _cartaoUpgrade() {
    return Container(
      width: double.infinity,
      margin: const EdgeInsets.only(bottom: 10),
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: corSucesso.withValues(alpha: 0.08),
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: corSucesso.withValues(alpha: 0.4)),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          const Text('Upgrade para o plano anual', style: TextStyle(fontWeight: FontWeight.w700)),
          const SizedBox(height: 4),
          const Text(
            'Pague a primeira cobrança do anual com crédito proporcional pelo tempo que ainda falta do mês atual. O novo ciclo de 12 meses começa na confirmação do pagamento.',
            style: TextStyle(color: Colors.white70, fontSize: 12),
          ),
          const SizedBox(height: 8),
          OutlinedButton.icon(
            onPressed: _ocupado == null ? () => _iniciarAssinatura('anual') : null,
            icon: _ocupado == 'assinar-anual'
                ? const SizedBox(height: 16, width: 16, child: CircularProgressIndicator(strokeWidth: 2))
                : const Icon(Icons.upgrade, size: 18),
            label: const Text('Fazer upgrade para o anual'),
          ),
        ],
      ),
    );
  }

  // -------------------------------------------------------------------------
  // Canais
  // -------------------------------------------------------------------------

  Widget _secaoCanais(AsyncValue<List<Canal>> canaisAsync) {
    return CartaoApp(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              const Expanded(child: Text('Canais de atendimento', style: TextStyle(fontWeight: FontWeight.w700))),
              TextButton.icon(
                onPressed: _ocupado == null ? _atualizarCanais : null,
                icon: const Icon(Icons.refresh, size: 18),
                label: const Text('Atualizar'),
              ),
            ],
          ),
          const SizedBox(height: 4),
          canaisAsync.when(
            loading: () => const Padding(
              padding: EdgeInsets.symmetric(vertical: 16),
              child: Center(child: SizedBox(height: 20, width: 20, child: CircularProgressIndicator(strokeWidth: 2))),
            ),
            error: (erro, _) => AvisoErro(mensagem: mensagemDeErro(erro)),
            data: (canais) => Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [for (final canal in canais) _linhaCanal(canal)],
            ),
          ),
          const SizedBox(height: 8),
          if (_urlMeta != null) _caixaUrlMeta(_urlMeta!),
          OutlinedButton.icon(
            key: const Key('ativar-conectar-meta'),
            onPressed: _ocupado == null ? _conectarMeta : null,
            icon: _ocupado == 'meta'
                ? const SizedBox(height: 16, width: 16, child: CircularProgressIndicator(strokeWidth: 2))
                : const Icon(Icons.link, size: 18),
            label: const Text('Conectar Meta (WhatsApp, Messenger e Instagram)'),
          ),
          const SizedBox(height: 8),
          const Text(
            'O widget do site já nasce conectado. Os canais Meta exigem assinatura ativa e a integração Meta configurada no servidor.',
            style: TextStyle(color: Colors.white70, fontSize: 12),
          ),
        ],
      ),
    );
  }

  Widget _linhaCanal(Canal canal) {
    final ocupado = _ocupado == 'canal-${canal.id}';
    final ehWidget = canal.tipo == 'widget';
    final cor = canal.status == 'conectado' ? corSucesso : (canal.status == 'erro' ? corPerigo : corAviso);
    final snippet = '<script src="https://SEU_DOMINIO/widget.js" data-chave="${canal.identificadorExterno}" async></script>';
    return Container(
      margin: const EdgeInsets.only(bottom: 8),
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: Colors.white.withValues(alpha: 0.04),
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: Colors.white10),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Expanded(child: Text(rotulosCanais[canal.tipo] ?? canal.tipo, style: const TextStyle(fontWeight: FontWeight.w600))),
              ChipStatus(rotulo: rotulosStatusCanal[canal.status] ?? canal.status, cor: cor),
            ],
          ),
          if (ehWidget) ...[
            const SizedBox(height: 6),
            const Text('Chave pública do widget:', style: TextStyle(color: Colors.white70, fontSize: 12)),
            const SizedBox(height: 2),
            Row(
              children: [
                Expanded(
                  child: SelectableText(canal.identificadorExterno, style: const TextStyle(fontFamily: 'monospace', fontSize: 12)),
                ),
                IconButton(
                  tooltip: 'Copiar chave',
                  icon: const Icon(Icons.copy, size: 18),
                  onPressed: () => _copiar(canal.identificadorExterno, 'Chave do widget copiada!'),
                ),
              ],
            ),
            const SizedBox(height: 4),
            const Text('No site do cliente, inclua:', style: TextStyle(color: Colors.white70, fontSize: 12)),
            const SizedBox(height: 4),
            Container(
              width: double.infinity,
              padding: const EdgeInsets.all(8),
              decoration: BoxDecoration(color: Colors.black26, borderRadius: BorderRadius.circular(8)),
              child: SelectableText(snippet, style: const TextStyle(fontFamily: 'monospace', fontSize: 11)),
            ),
            Align(
              alignment: Alignment.centerRight,
              child: TextButton.icon(
                onPressed: () => _copiar(snippet, 'Código do widget copiado!'),
                icon: const Icon(Icons.copy, size: 16),
                label: const Text('Copiar código'),
              ),
            ),
          ] else ...[
            const SizedBox(height: 4),
            Row(
              children: [
                Expanded(
                  child: Text('Identificador: ${canal.identificadorExterno}', style: const TextStyle(color: Colors.white70, fontSize: 12)),
                ),
                TextButton(
                  onPressed: ocupado ? null : () => _desconectarCanal(canal),
                  child: const Text('Desconectar', style: TextStyle(color: corPerigo)),
                ),
              ],
            ),
          ],
        ],
      ),
    );
  }

  Widget _caixaUrlMeta(String url) {
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.all(12),
      margin: const EdgeInsets.only(bottom: 10),
      decoration: BoxDecoration(
        color: corMarca.withValues(alpha: 0.08),
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: corMarca.withValues(alpha: 0.5)),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          const Text('Autorize na Meta', style: TextStyle(fontWeight: FontWeight.w700)),
          const SizedBox(height: 4),
          const Text(
            'Abra o link no navegador, autorize o acesso às páginas/WhatsApp e depois toque em "Atualizar" nos canais.',
            style: TextStyle(color: Colors.white70, fontSize: 12),
          ),
          const SizedBox(height: 8),
          Container(
            width: double.infinity,
            padding: const EdgeInsets.all(8),
            decoration: BoxDecoration(color: Colors.black26, borderRadius: BorderRadius.circular(8)),
            child: SelectableText(url, style: const TextStyle(fontFamily: 'monospace', fontSize: 11)),
          ),
          const SizedBox(height: 8),
          Wrap(
            spacing: 8,
            runSpacing: 8,
            children: [
              FilledButton.icon(
                onPressed: () => _copiar(url, 'Link copiado! Abra no navegador e autorize.'),
                icon: const Icon(Icons.copy, size: 18),
                label: const Text('Copiar link de autorização'),
              ),
              TextButton(
                onPressed: () => setState(() => _urlMeta = null),
                child: const Text('Fechar'),
              ),
            ],
          ),
        ],
      ),
    );
  }
}
