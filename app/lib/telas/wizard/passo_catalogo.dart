import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../core/erros.dart';
import '../../core/modelos.dart';
import '../../core/rotulos.dart';
import '../../estado/providers.dart';
import '../../core/telemetria.dart';
import '../../tema.dart';
import '../comuns.dart';

const int catalogoMaximo = 10;

/// Passo 5 do wizard: catálogo de serviços e produtos (0 a 10 itens).
class PassoCatalogo extends ConsumerStatefulWidget {
  const PassoCatalogo({super.key, required this.agenteId});

  final String agenteId;

  @override
  ConsumerState<PassoCatalogo> createState() => _PassoCatalogoState();
}

class _PassoCatalogoState extends ConsumerState<PassoCatalogo> {
  String? _ocupadoId;
  String? _erro;

  Future<void> _abrirDialogo([ItemCatalogo? item]) async {
    final salvo = await showDialog<bool>(
      context: context,
      builder: (_) => DialogoItem(agenteId: widget.agenteId, item: item),
    );
    if (salvo == true) {
      ref.invalidate(catalogoProvider(widget.agenteId));
      if (mounted) setState(() => _erro = null);
    }
  }

  Future<void> _alternarAtivo(ItemCatalogo item, bool ativo) async {
    setState(() {
      _ocupadoId = item.id;
      _erro = null;
    });
    try {
      await ref.read(apiProvider).atualizarItem(
            item.id,
            EntradaItem(
              nome: item.nome,
              tipo: item.tipo,
              precoCentavos: item.precoCentavos,
              duracao: item.duracao,
              duracaoUnidade: item.duracaoUnidade,
              link: item.link,
              ativo: ativo,
            ),
          );
      ref.invalidate(catalogoProvider(widget.agenteId));
    } on ApiException catch (erro) {
      if (mounted) setState(() => _erro = erro.mensagemAmigavel);
    } catch (_) {
      if (mounted) setState(() => _erro = 'Não foi possível atualizar o item.');
    } finally {
      if (mounted) setState(() => _ocupadoId = null);
    }
  }

  Future<void> _excluir(ItemCatalogo item) async {
    final confirmado = await confirmar(
      context,
      titulo: 'Excluir item',
      mensagem: 'Excluir "${item.nome}" do catálogo?',
      confirmarTexto: 'Excluir',
      destrutivo: true,
    );
    if (!confirmado || !mounted) return;
    setState(() {
      _ocupadoId = item.id;
      _erro = null;
    });
    try {
      await ref.read(apiProvider).excluirItem(item.id);
      ref.invalidate(catalogoProvider(widget.agenteId));
    } on ApiException catch (erro) {
      if (mounted) setState(() => _erro = erro.mensagemAmigavel);
    } catch (_) {
      if (mounted) setState(() => _erro = 'Não foi possível excluir o item.');
    } finally {
      if (mounted) setState(() => _ocupadoId = null);
    }
  }

  @override
  Widget build(BuildContext context) {
    final tema = Theme.of(context);
    final catalogo = ref.watch(catalogoProvider(widget.agenteId));
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        const TituloSecao(
          'Catálogo',
          subtitulo: 'Serviços e produtos que o agente pode oferecer (até 10 itens). Serviços exigem "Realiza agendamentos" no passo Atendimento; produtos exigem "Vende produtos" no passo Vendas.',
        ),
        if (_erro != null) AvisoErro(mensagem: _erro!),
        catalogo.when(
          loading: () => const Padding(
            padding: EdgeInsets.symmetric(vertical: 32),
            child: Center(child: CircularProgressIndicator()),
          ),
          error: (erro, _) => Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              AvisoErro(mensagem: mensagemDeErro(erro)),
              OutlinedButton.icon(
                onPressed: () => ref.invalidate(catalogoProvider(widget.agenteId)),
                icon: const Icon(Icons.refresh),
                label: const Text('Tentar novamente'),
              ),
            ],
          ),
          data: (itens) {
            return Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                Row(
                  children: [
                    Expanded(
                      child: Text(
                        '${itens.length} de $catalogoMaximo itens',
                        style: tema.textTheme.bodyMedium?.copyWith(color: Colors.white70),
                      ),
                    ),
                    FilledButton.icon(
                      key: const Key('catalogo-adicionar'),
                      onPressed: itens.length >= catalogoMaximo ? null : () => _abrirDialogo(),
                      icon: const Icon(Icons.add),
                      label: const Text('Adicionar item'),
                    ),
                  ],
                ),
                const SizedBox(height: 12),
                if (itens.isEmpty)
                  const CartaoApp(
                    child: Text(
                      'Nenhum item cadastrado. Sem catálogo, o agente ainda conversa e encaminha para o responsável; com itens, ele informa preços, durações e links.',
                    ),
                  )
                else
                  for (final item in itens) _cartaoItem(item),
              ],
            );
          },
        ),
      ],
    );
  }

  Widget _cartaoItem(ItemCatalogo item) {
    final ocupado = _ocupadoId == item.id;
    final detalhes = <String>[
      formatarReais(item.precoCentavos),
      rotulosTiposItem[item.tipo] ?? item.tipo,
      if (item.duracao != null && item.duracao! > 0) '${item.duracao} ${rotulosUnidades[item.duracaoUnidade] ?? item.duracaoUnidade}',
    ];
    return CartaoApp(
      padding: const EdgeInsets.fromLTRB(14, 10, 6, 10),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Expanded(
                child: Text(
                  item.nome,
                  style: const TextStyle(fontWeight: FontWeight.w700),
                ),
              ),
              Switch(
                value: item.ativo,
                onChanged: ocupado ? null : (valor) => _alternarAtivo(item, valor),
              ),
              PopupMenuButton<String>(
                tooltip: 'Ações do item',
                enabled: !ocupado,
                onSelected: (acao) {
                  if (acao == 'editar') _abrirDialogo(item);
                  if (acao == 'excluir') _excluir(item);
                },
                itemBuilder: (_) => const [
                  PopupMenuItem(value: 'editar', child: Text('Editar')),
                  PopupMenuItem(value: 'excluir', child: Text('Excluir')),
                ],
              ),
            ],
          ),
          Padding(
            padding: const EdgeInsets.only(right: 8),
            child: Wrap(
              spacing: 8,
              runSpacing: 6,
              crossAxisAlignment: WrapCrossAlignment.center,
              children: [
                Text(detalhes.join(' · '), style: const TextStyle(color: Colors.white70)),
                if (!item.ativo) const ChipStatus(rotulo: 'Inativo', cor: corAviso),
                if (ocupado) const SizedBox(height: 14, width: 14, child: CircularProgressIndicator(strokeWidth: 2)),
              ],
            ),
          ),
          if (item.link.isNotEmpty)
            Padding(
              padding: const EdgeInsets.only(top: 4, right: 8),
              child: Text(item.link, maxLines: 1, overflow: TextOverflow.ellipsis, style: const TextStyle(color: Color(0xFF93C5FD), fontSize: 12)),
            ),
        ],
      ),
    );
  }
}

/// Diálogo de criação/edição de item do catálogo.
class DialogoItem extends ConsumerStatefulWidget {
  const DialogoItem({super.key, required this.agenteId, this.item});

  final String agenteId;
  final ItemCatalogo? item;

  @override
  ConsumerState<DialogoItem> createState() => _DialogoItemState();
}

class _DialogoItemState extends ConsumerState<DialogoItem> {
  late final TextEditingController _nome;
  late final TextEditingController _preco;
  late final TextEditingController _duracao;
  late final TextEditingController _link;
  late String _tipo;
  late String _unidade;
  late bool _ativo;
  bool _salvando = false;
  bool _tentouSalvar = false;
  Map<String, String> _errosServidor = const {};
  String? _erroGeral;

  @override
  void initState() {
    super.initState();
    final item = widget.item;
    _nome = TextEditingController(text: item?.nome ?? '');
    _preco = TextEditingController(text: item == null ? '' : _valorInput(item.precoCentavos));
    _duracao = TextEditingController(text: item?.duracao?.toString() ?? '');
    _link = TextEditingController(text: item?.link ?? '');
    _tipo = item?.tipo ?? 'servico';
    _unidade = item?.duracaoUnidade.isNotEmpty == true ? item!.duracaoUnidade : (_tipo == 'produto_virtual' ? 'dia' : 'minuto');
    _ativo = item?.ativo ?? true;
  }

  @override
  void dispose() {
    _nome.dispose();
    _preco.dispose();
    _duracao.dispose();
    _link.dispose();
    super.dispose();
  }

  static String _valorInput(int centavos) {
    final inteiro = centavos ~/ 100;
    final resto = (centavos % 100).toString().padLeft(2, '0');
    return '$inteiro,$resto';
  }

  bool get _exigeDuracao => _tipo == 'servico' || _tipo == 'produto_virtual';

  String? _erroLocal(String campo) {
    if (!_tentouSalvar) return null;
    switch (campo) {
      case 'nome':
        return _nome.text.trim().isEmpty ? 'Informe o nome do item.' : null;
      case 'preco_centavos':
        final centavos = parseCentavos(_preco.text);
        if (centavos == null) return 'Informe um preço válido (ex.: 199,90).';
        if (centavos < 0) return 'O preço não pode ser negativo.';
        return null;
      case 'duracao':
        if (!_exigeDuracao) return null;
        final duracao = int.tryParse(_duracao.text.trim());
        return (duracao == null || duracao <= 0) ? 'Informe uma duração maior que zero.' : null;
      case 'link':
        final link = _link.text.trim();
        if (link.isNotEmpty && !link.startsWith('http://') && !link.startsWith('https://')) {
          return 'Informe um link http(s) válido.';
        }
        return null;
    }
    return null;
  }

  String? _erroDe(String campo) => _errosServidor[campo] ?? _erroLocal(campo);

  Future<void> _salvar() async {
    if (_salvando) return;
    setState(() {
      _tentouSalvar = true;
      _errosServidor = const {};
      _erroGeral = null;
    });
    if (_erroLocal('nome') != null || _erroLocal('preco_centavos') != null || _erroLocal('duracao') != null || _erroLocal('link') != null) {
      return;
    }
    final centavos = parseCentavos(_preco.text)!;
    final duracao = _exigeDuracao ? int.parse(_duracao.text.trim()) : null;
    final entrada = EntradaItem(
      nome: _nome.text.trim(),
      tipo: _tipo,
      precoCentavos: centavos,
      duracao: duracao,
      duracaoUnidade: _exigeDuracao ? _unidade : '',
      link: _link.text.trim(),
      ativo: _ativo,
    );
    setState(() => _salvando = true);
    try {
      final api = ref.read(apiProvider);
      if (widget.item == null) {
        await api.criarItem(widget.agenteId, entrada);
      } else {
        await api.atualizarItem(widget.item!.id, entrada);
      }
      ref.read(telemetriaProvider).registrarEvento(Eventos.salvarItemCatalogo, {'acao': widget.item == null ? 'criar' : 'editar'});
      if (mounted) Navigator.of(context).pop(true);
    } on ApiException catch (erro) {
      if (mounted) {
        setState(() {
          _errosServidor = erro.campos;
          _erroGeral = erro.campos.isNotEmpty ? erro.campos.values.toSet().join(' ') : erro.mensagemAmigavel;
        });
      }
    } catch (_) {
      if (mounted) setState(() => _erroGeral = 'Não foi possível salvar o item. Tente novamente.');
    } finally {
      if (mounted) setState(() => _salvando = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final tema = Theme.of(context);
    return AlertDialog(
      title: Text(widget.item == null ? 'Novo item do catálogo' : 'Editar item'),
      content: SizedBox(
        width: 460,
        child: SingleChildScrollView(
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              if (_erroGeral != null) AvisoErro(mensagem: _erroGeral!),
              TextField(
                key: const Key('item-nome'),
                controller: _nome,
                textInputAction: TextInputAction.next,
                decoration: InputDecoration(labelText: 'Nome', hintText: 'Ex.: Corte masculino', errorText: _erroDe('nome')),
                onChanged: (_) => setState(() => _errosServidor = {..._errosServidor}..remove('nome')),
              ),
              const SizedBox(height: 12),
              InputDecorator(
                decoration: InputDecoration(labelText: 'Tipo', errorText: _errosServidor['tipo']),
                child: DropdownButtonHideUnderline(
                  child: DropdownButton<String>(
                    value: _tipo,
                    isExpanded: true,
                    items: rotulosTiposItem.entries.map((e) => DropdownMenuItem(value: e.key, child: Text(e.value))).toList(),
                    onChanged: (valor) {
                      if (valor == null) return;
                      setState(() {
                        _tipo = valor;
                        _errosServidor = {..._errosServidor}..remove('tipo');
                        if (_tipo == 'produto_virtual') _unidade = 'dia';
                        if (_tipo != 'servico' && _tipo != 'produto_virtual') {
                          _duracao.clear();
                        }
                      });
                    },
                  ),
                ),
              ),
              const SizedBox(height: 12),
              TextField(
                key: const Key('item-preco'),
                controller: _preco,
                keyboardType: const TextInputType.numberWithOptions(decimal: true),
                decoration: InputDecoration(
                  labelText: 'Preço (R\$)',
                  hintText: 'Ex.: 199,90',
                  prefixIcon: const Icon(Icons.attach_money),
                  errorText: _erroDe('preco_centavos'),
                ),
                onChanged: (_) => setState(() => _errosServidor = {..._errosServidor}..remove('preco_centavos')),
              ),
              if (_exigeDuracao) ...[
                const SizedBox(height: 12),
                Row(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Expanded(
                      child: TextField(
                        key: const Key('item-duracao'),
                        controller: _duracao,
                        keyboardType: TextInputType.number,
                        decoration: InputDecoration(
                          labelText: 'Duração',
                          hintText: 'Ex.: 40',
                          errorText: _erroDe('duracao'),
                        ),
                        onChanged: (_) => setState(() => _errosServidor = {..._errosServidor}..remove('duracao')),
                      ),
                    ),
                    const SizedBox(width: 12),
                    Expanded(
                      child: InputDecorator(
                        decoration: InputDecoration(labelText: 'Unidade', errorText: _errosServidor['duracao_unidade']),
                        child: DropdownButtonHideUnderline(
                          child: DropdownButton<String>(
                            value: _tipo == 'produto_virtual' ? 'dia' : _unidade,
                            isExpanded: true,
                            items: (_tipo == 'produto_virtual' ? const ['dia'] : const ['minuto', 'hora', 'dia'])
                                .map((u) => DropdownMenuItem(value: u, child: Text(rotulosUnidades[u] ?? u)))
                                .toList(),
                            onChanged: _tipo == 'produto_virtual'
                                ? null
                                : (valor) {
                                    if (valor != null) setState(() => _unidade = valor);
                                  },
                          ),
                        ),
                      ),
                    ),
                  ],
                ),
                if (_tipo == 'produto_virtual')
                  Padding(
                    padding: const EdgeInsets.only(top: 6),
                    child: Text('Produto virtual usa duração em dias (acesso por X dias).', style: tema.textTheme.bodySmall?.copyWith(color: Colors.white70)),
                  ),
              ],
              const SizedBox(height: 12),
              TextField(
                controller: _link,
                keyboardType: TextInputType.url,
                autocorrect: false,
                decoration: InputDecoration(
                  labelText: 'Link (opcional)',
                  hintText: 'https://...',
                  prefixIcon: const Icon(Icons.link),
                  errorText: _erroDe('link'),
                ),
                onChanged: (_) => setState(() => _errosServidor = {..._errosServidor}..remove('link')),
              ),
              const SizedBox(height: 8),
              SwitchListTile(
                contentPadding: EdgeInsets.zero,
                title: const Text('Item ativo'),
                subtitle: const Text('Itens inativos não entram no atendimento.'),
                value: _ativo,
                onChanged: (valor) => setState(() => _ativo = valor),
              ),
            ],
          ),
        ),
      ),
      actions: [
        TextButton(
          onPressed: _salvando ? null : () => Navigator.of(context).pop(false),
          child: const Text('Cancelar'),
        ),
        FilledButton(
          key: const Key('item-salvar'),
          onPressed: _salvando ? null : _salvar,
          child: _salvando
              ? const SizedBox(height: 18, width: 18, child: CircularProgressIndicator(strokeWidth: 2))
              : const Text('Salvar item'),
        ),
      ],
    );
  }
}
