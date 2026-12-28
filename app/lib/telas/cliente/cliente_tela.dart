import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../core/erros.dart';
import '../../core/modelos.dart';
import '../../core/rotulos.dart';
import '../../core/telemetria.dart';
import '../../estado/providers.dart';
import '../../tema.dart';
import '../comuns.dart';

/// Mensagem amigável para os erros da área do cliente.
String mensagemErroCliente(Object erro) {
  if (erro is ApiException) {
    switch (erro.codigo) {
      case 'widget_nao_encontrado':
        return 'Atendimento não encontrado. Confira o link ou o código do convite.';
      case 'agente_nao_publicado':
        return 'Este atendimento ainda não está disponível. Tente novamente mais tarde.';
      case 'assinatura_inativa':
        return 'Atendimento temporariamente indisponível. Tente novamente mais tarde.';
    }
  }
  return mensagemDeErro(erro);
}

/// Experiência do cliente: catálogo, conversa com o agente e agendamento.
class ClienteTela extends ConsumerStatefulWidget {
  const ClienteTela({super.key, required this.chave});

  final String chave;

  @override
  ConsumerState<ClienteTela> createState() => _ClienteTelaState();
}

class _ClienteTelaState extends ConsumerState<ClienteTela> {
  bool _aberturaRegistrada = false;

  @override
  Widget build(BuildContext context) {
    final vitrine = ref.watch(vitrineProvider(widget.chave));
    return vitrine.when(
      loading: () => const TelaCarregando(mensagem: 'Carregando atendimento...'),
      error: (erro, _) => TelaErro(
        titulo: 'Atendimento',
        mensagem: mensagemErroCliente(erro),
        onTentarNovamente: () => ref.invalidate(vitrineProvider(widget.chave)),
      ),
      data: (dados) {
        if (!_aberturaRegistrada) {
          _aberturaRegistrada = true;
          ref.read(telemetriaProvider).registrarEvento(Eventos.abrirCliente, {'origem': 'direto'});
        }
        return _ClienteConteudo(chave: widget.chave, vitrine: dados);
      },
    );
  }
}

class _ClienteConteudo extends StatelessWidget {
  const _ClienteConteudo({required this.chave, required this.vitrine});

  final String chave;
  final Vitrine vitrine;

  @override
  Widget build(BuildContext context) {
    final tema = Theme.of(context);
    final abas = <Widget>[
      const Tab(text: 'Catálogo'),
      const Tab(text: 'Conversar'),
      if (vitrine.podeAgendar) const Tab(text: 'Agendar'),
    ];
    final paginas = <Widget>[
      _AbaCatalogo(vitrine: vitrine),
      _AbaConversa(chave: chave, nomeAgente: vitrine.agenteNome),
      if (vitrine.podeAgendar) _AbaAgendamento(chave: chave, vitrine: vitrine),
    ];
    return DefaultTabController(
      length: abas.length,
      child: Scaffold(
        appBar: AppBar(
          title: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                vitrine.agenteNome.trim().isEmpty ? 'Atendimento' : vitrine.agenteNome,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
              ),
              if (vitrine.empresaNome.trim().isNotEmpty)
                Text(
                  vitrine.empresaNome,
                  style: tema.textTheme.bodySmall?.copyWith(color: Colors.white70),
                ),
            ],
          ),
          bottom: TabBar(tabs: abas),
        ),
        body: TabBarView(children: paginas),
      ),
    );
  }
}

// ---------------------------------------------------------------------------
// Catálogo
// ---------------------------------------------------------------------------

class _AbaCatalogo extends StatelessWidget {
  const _AbaCatalogo({required this.vitrine});

  final Vitrine vitrine;

  @override
  Widget build(BuildContext context) {
    final tema = Theme.of(context);
    return ListView(
      padding: const EdgeInsets.all(16),
      children: [
        if (vitrine.agenteApresentacao.trim().isNotEmpty)
          Padding(
            padding: const EdgeInsets.only(bottom: 12),
            child: Text(
              vitrine.agenteApresentacao.trim(),
              style: tema.textTheme.bodyMedium?.copyWith(color: Colors.white70),
            ),
          ),
        const TituloSecao('Catálogo', subtitulo: 'Serviços e produtos oferecidos.'),
        if (vitrine.catalogo.isEmpty)
          const CartaoApp(child: Text('A empresa ainda não cadastrou serviços ou produtos.'))
        else
          for (final item in vitrine.catalogo) _CartaoItemVitrine(item: item),
        if (vitrine.podeAgendar || vitrine.agendamentoHabilitado)
          Padding(
            padding: const EdgeInsets.only(top: 4),
            child: Text(
              vitrine.podeAgendar
                  ? 'Use a aba "Agendar" para marcar um horário ou a aba "Conversar" para tirar dúvidas.'
                  : 'Use a aba "Conversar" para tirar dúvidas com o atendimento.',
              style: tema.textTheme.bodySmall?.copyWith(color: Colors.white70),
            ),
          ),
      ],
    );
  }
}

class _CartaoItemVitrine extends StatelessWidget {
  const _CartaoItemVitrine({required this.item});

  final ItemVitrine item;

  @override
  Widget build(BuildContext context) {
    final detalhes = <String>[
      formatarReais(item.precoCentavos),
      rotulosTiposItem[item.tipo] ?? item.tipo,
      if (item.duracao != null && item.duracao! > 0) '${item.duracao} ${rotulosUnidades[item.duracaoUnidade] ?? item.duracaoUnidade}',
    ];
    return CartaoApp(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(item.nome, style: const TextStyle(fontWeight: FontWeight.w700)),
          const SizedBox(height: 4),
          Text(detalhes.join(' · '), style: const TextStyle(color: Colors.white70)),
          if (item.agendavel)
            const Padding(
              padding: EdgeInsets.only(top: 8),
              child: ChipStatus(rotulo: 'Agendável', cor: corSucesso),
            ),
          if (item.link.isNotEmpty)
            Padding(
              padding: const EdgeInsets.only(top: 6),
              child: SelectableText(item.link, style: const TextStyle(color: Color(0xFF93C5FD), fontSize: 12)),
            ),
        ],
      ),
    );
  }
}

// ---------------------------------------------------------------------------
// Conversa com o agente (API pública do widget)
// ---------------------------------------------------------------------------

class _MensagemCliente {
  const _MensagemCliente(this.autor, this.texto);

  final String autor; // 'cliente' | 'agente'
  final String texto;
}

class _AbaConversa extends ConsumerStatefulWidget {
  const _AbaConversa({required this.chave, required this.nomeAgente});

  final String chave;
  final String nomeAgente;

  @override
  ConsumerState<_AbaConversa> createState() => _AbaConversaState();
}

class _AbaConversaState extends ConsumerState<_AbaConversa> with AutomaticKeepAliveClientMixin {
  final _mensagens = <_MensagemCliente>[];
  final _controle = TextEditingController();
  final _rolagem = ScrollController();
  bool _enviando = false;
  String? _erro;

  @override
  bool get wantKeepAlive => true;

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
        duration: const Duration(milliseconds: 200),
        curve: Curves.easeOut,
      );
    });
  }

  Future<void> _enviar() async {
    final texto = _controle.text.trim();
    if (texto.isEmpty || _enviando) return;
    FocusScope.of(context).unfocus();
    String contato;
    try {
      contato = await ref.read(contatoClienteProvider(widget.chave).future);
    } catch (_) {
      contato = 'app-visitante';
    }
    if (!mounted) return;
    setState(() {
      _mensagens.add(_MensagemCliente('cliente', texto));
      _controle.clear();
      _enviando = true;
      _erro = null;
    });
    _rolarParaFim();
    try {
      final resposta = await ref.read(apiProvider).conversarWidget(widget.chave, contato, texto);
      if (!mounted) return;
      setState(() {
        _mensagens.add(_MensagemCliente('agente', resposta.trim().isEmpty ? '(sem resposta)' : resposta.trim()));
      });
      ref.read(telemetriaProvider).registrarEvento(Eventos.mensagemCliente);
    } on ApiException catch (erro) {
      if (mounted) setState(() => _erro = mensagemErroCliente(erro));
    } catch (_) {
      if (mounted) setState(() => _erro = 'Não foi possível enviar a mensagem. Tente novamente.');
    } finally {
      if (mounted) setState(() => _enviando = false);
      _rolarParaFim();
    }
  }

  @override
  Widget build(BuildContext context) {
    super.build(context);
    final tema = Theme.of(context);
    return Column(
      children: [
        if (_erro != null)
          Padding(
            padding: const EdgeInsets.fromLTRB(16, 12, 16, 0),
            child: AvisoErro(mensagem: _erro!),
          ),
        Expanded(
          child: _mensagens.isEmpty
              ? Center(
                  child: Padding(
                    padding: const EdgeInsets.all(24),
                    child: Text(
                      'Envie uma mensagem para conversar com ${widget.nomeAgente.isEmpty ? 'o atendimento' : widget.nomeAgente}. Ex.: "Quais serviços vocês têm?"',
                      textAlign: TextAlign.center,
                      style: tema.textTheme.bodyMedium?.copyWith(color: Colors.white70),
                    ),
                  ),
                )
              : ListView.builder(
                  controller: _rolagem,
                  padding: const EdgeInsets.all(16),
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
        SafeArea(
          top: false,
          child: Padding(
            padding: const EdgeInsets.fromLTRB(12, 8, 12, 12),
            child: Row(
              crossAxisAlignment: CrossAxisAlignment.end,
              children: [
                Expanded(
                  child: TextField(
                    key: const Key('cliente-mensagem'),
                    controller: _controle,
                    minLines: 1,
                    maxLines: 4,
                    textInputAction: TextInputAction.send,
                    onSubmitted: (_) => _enviar(),
                    decoration: const InputDecoration(hintText: 'Escreva sua mensagem...'),
                  ),
                ),
                const SizedBox(width: 8),
                IconButton.filled(
                  key: const Key('cliente-enviar'),
                  tooltip: 'Enviar',
                  onPressed: _enviando ? null : _enviar,
                  icon: const Icon(Icons.send),
                ),
              ],
            ),
          ),
        ),
      ],
    );
  }
}

// ---------------------------------------------------------------------------
// Agendamento
// ---------------------------------------------------------------------------

class _AbaAgendamento extends ConsumerStatefulWidget {
  const _AbaAgendamento({required this.chave, required this.vitrine});

  final String chave;
  final Vitrine vitrine;

  @override
  ConsumerState<_AbaAgendamento> createState() => _AbaAgendamentoState();
}

class _AbaAgendamentoState extends ConsumerState<_AbaAgendamento> with AutomaticKeepAliveClientMixin {
  late String _itemId;
  late DateTime _data;
  late List<DateTime> _datas;
  String? _hora;
  final _nome = TextEditingController();
  final _contato = TextEditingController();
  bool _enviando = false;
  String? _erro;
  AgendamentoCliente? _sucesso;

  @override
  bool get wantKeepAlive => true;

  static String dataIso(DateTime data) {
    final mes = data.month.toString().padLeft(2, '0');
    final dia = data.day.toString().padLeft(2, '0');
    return '${data.year.toString().padLeft(4, '0')}-$mes-$dia';
  }

  static String _rotuloDia(DateTime data) => '${rotulosDiasCurtos[data.weekday - 1] ?? ''} ${data.day.toString().padLeft(2, '0')}/${data.month.toString().padLeft(2, '0')}';

  static DateTime? _lerDataIso(String texto) {
    final partes = texto.split('-');
    if (partes.length != 3) return null;
    final ano = int.tryParse(partes[0]);
    final mes = int.tryParse(partes[1]);
    final dia = int.tryParse(partes[2]);
    if (ano == null || mes == null || dia == null) return null;
    return DateTime(ano, mes, dia);
  }

  /// Próximas datas em que o agente funciona (0 = segunda ... 6 = domingo).
  static List<DateTime> proximasDatas(Vitrine vitrine, DateTime agora, {int quantidade = 6}) {
    final resultado = <DateTime>[];
    final hoje = DateTime(agora.year, agora.month, agora.day);
    for (var i = 0; i < 30 && resultado.length < quantidade; i++) {
      final dia = hoje.add(Duration(days: i));
      final indice = dia.weekday - 1;
      if (vitrine.diasFuncionamento.contains(indice) && vitrine.horariosPorDia.containsKey('$indice')) {
        resultado.add(dia);
      }
    }
    return resultado;
  }

  @override
  void initState() {
    super.initState();
    final agendaveis = widget.vitrine.itensAgendaveis;
    _itemId = agendaveis.isEmpty ? '' : agendaveis.first.id;
    _datas = proximasDatas(widget.vitrine, DateTime.now());
    _data = _datas.isNotEmpty ? _datas.first : DateTime.now();
  }

  @override
  void dispose() {
    _nome.dispose();
    _contato.dispose();
    super.dispose();
  }

  Future<void> _confirmar(ItemVitrine item, String data) async {
    if (_enviando) return;
    final nome = _nome.text.trim();
    final contato = _contato.text.trim();
    if (_hora == null) {
      setState(() => _erro = 'Escolha um horário livre.');
      return;
    }
    if (nome.isEmpty || contato.isEmpty) {
      setState(() => _erro = 'Informe seu nome e um contato (WhatsApp ou e-mail).');
      return;
    }
    FocusScope.of(context).unfocus();
    setState(() {
      _enviando = true;
      _erro = null;
    });
    final consulta = (chave: widget.chave, itemId: item.id, data: data);
    try {
      final agendamento = await ref.read(apiProvider).agendarWidget(
            widget.chave,
            itemId: item.id,
            data: data,
            horaInicio: _hora!,
            clienteNome: nome,
            clienteContato: contato,
          );
      ref.invalidate(disponibilidadeProvider(consulta));
      ref.read(telemetriaProvider).registrarEvento(Eventos.agendarHorario, {'duracao_min': item.duracaoMinutos ?? 0});
      if (!mounted) return;
      setState(() {
        _sucesso = agendamento;
        _nome.clear();
        _contato.clear();
      });
    } on ApiException catch (erro) {
      if (!mounted) return;
      ref.invalidate(disponibilidadeProvider(consulta));
      setState(() {
        _erro = erro.campos.isNotEmpty ? erro.campos.values.toSet().join(' ') : erro.mensagemAmigavel;
        if (erro.codigo == 'horario_indisponivel' || erro.campos.containsKey('hora_inicio')) _hora = null;
      });
    } catch (_) {
      if (mounted) setState(() => _erro = 'Não foi possível confirmar o agendamento. Tente novamente.');
    } finally {
      if (mounted) setState(() => _enviando = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    super.build(context);
    final tema = Theme.of(context);
    final sucesso = _sucesso;
    if (sucesso != null) return _telaSucesso(tema, sucesso);

    final agendaveis = widget.vitrine.itensAgendaveis;
    final item = agendaveis.where((i) => i.id == _itemId).firstOrNull ?? agendaveis.first;
    final data = dataIso(_data);
    final consulta = (chave: widget.chave, itemId: item.id, data: data);
    final disponibilidade = ref.watch(disponibilidadeProvider(consulta));

    return ListView(
      padding: const EdgeInsets.all(16),
      children: [
        const TituloSecao('Agendar horário', subtitulo: 'Escolha o serviço, o dia e um horário livre.'),
        if (_erro != null) AvisoErro(mensagem: _erro!),
        Text('Serviço', style: tema.textTheme.labelLarge),
        const SizedBox(height: 6),
        InputDecorator(
          decoration: const InputDecoration(),
          child: DropdownButtonHideUnderline(
            child: DropdownButton<String>(
              key: const Key('agendar-item'),
              value: item.id,
              isExpanded: true,
              items: agendaveis
                  .map((i) => DropdownMenuItem(
                        value: i.id,
                        child: Text(
                          '${i.nome} · ${formatarReais(i.precoCentavos)} · ${i.duracao} ${rotulosUnidades[i.duracaoUnidade] ?? i.duracaoUnidade}',
                          overflow: TextOverflow.ellipsis,
                        ),
                      ))
                  .toList(),
              onChanged: _enviando
                  ? null
                  : (valor) {
                      if (valor == null) return;
                      setState(() {
                        _itemId = valor;
                        _hora = null;
                        _erro = null;
                      });
                    },
            ),
          ),
        ),
        const SizedBox(height: 14),
        Text('Dia', style: tema.textTheme.labelLarge),
        const SizedBox(height: 6),
        if (_datas.isEmpty)
          const Text('Não há datas disponíveis para agendamento no momento.', style: TextStyle(color: Colors.white70))
        else
          Wrap(
            spacing: 8,
            runSpacing: 8,
            children: [
              for (final dia in _datas)
                ChoiceChip(
                  key: Key('agendar-data-${dataIso(dia)}'),
                  label: Text(_rotuloDia(dia)),
                  selected: dataIso(dia) == data,
                  onSelected: _enviando
                      ? null
                      : (_) {
                          setState(() {
                            _data = dia;
                            _hora = null;
                            _erro = null;
                          });
                        },
                ),
            ],
          ),
        const SizedBox(height: 14),
        Text('Horário', style: tema.textTheme.labelLarge),
        const SizedBox(height: 6),
        disponibilidade.when(
          loading: () => const Padding(
            padding: EdgeInsets.symmetric(vertical: 12),
            child: Center(child: SizedBox(height: 20, width: 20, child: CircularProgressIndicator(strokeWidth: 2))),
          ),
          error: (erro, _) => Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              AvisoErro(mensagem: mensagemErroCliente(erro)),
              OutlinedButton.icon(
                onPressed: () => ref.invalidate(disponibilidadeProvider(consulta)),
                icon: const Icon(Icons.refresh, size: 18),
                label: const Text('Tentar novamente'),
              ),
            ],
          ),
          data: (disp) {
            if (disp.horarios.isEmpty) {
              return const Text('Nenhum horário livre nesta data. Escolha outro dia.', style: TextStyle(color: Colors.white70));
            }
            return Wrap(
              spacing: 8,
              runSpacing: 8,
              children: [
                for (final hora in disp.horarios)
                  ChoiceChip(
                    key: Key('agendar-hora-$hora'),
                    label: Text(hora),
                    selected: _hora == hora,
                    onSelected: _enviando
                        ? null
                        : (_) {
                            setState(() {
                              _hora = hora;
                              _erro = null;
                            });
                          },
                  ),
              ],
            );
          },
        ),
        const SizedBox(height: 16),
        TextField(
          key: const Key('agendar-nome'),
          controller: _nome,
          textInputAction: TextInputAction.next,
          decoration: const InputDecoration(labelText: 'Seu nome', prefixIcon: Icon(Icons.person_outline)),
        ),
        const SizedBox(height: 10),
        TextField(
          key: const Key('agendar-contato'),
          controller: _contato,
          textInputAction: TextInputAction.done,
          decoration: const InputDecoration(
            labelText: 'WhatsApp ou e-mail',
            hintText: '(11) 99999-0000',
            prefixIcon: Icon(Icons.contact_phone_outlined),
          ),
        ),
        const SizedBox(height: 16),
        FilledButton.icon(
          key: const Key('agendar-confirmar'),
          onPressed: _enviando ? null : () => _confirmar(item, data),
          icon: _enviando
              ? const SizedBox(height: 16, width: 16, child: CircularProgressIndicator(strokeWidth: 2))
              : const Icon(Icons.event_available),
          label: Text(_hora == null ? 'Escolha um horário' : 'Confirmar agendamento às $_hora'),
        ),
      ],
    );
  }

  Widget _telaSucesso(ThemeData tema, AgendamentoCliente agendamento) {
    final data = _lerDataIso(agendamento.data);
    final dataTexto = data == null ? agendamento.data : '${_rotuloDia(data)}/${data.year}';
    return ListView(
      padding: const EdgeInsets.all(16),
      children: [
        CartaoApp(
          padding: const EdgeInsets.all(24),
          child: Column(
            children: [
              const Icon(Icons.check_circle_outline, color: corSucesso, size: 56),
              const SizedBox(height: 10),
              Text('Horário marcado!', style: tema.textTheme.titleLarge?.copyWith(fontWeight: FontWeight.w700)),
              const SizedBox(height: 14),
              Text(agendamento.itemNome, textAlign: TextAlign.center, style: const TextStyle(fontWeight: FontWeight.w700, fontSize: 16)),
              const SizedBox(height: 4),
              Text('$dataTexto às ${agendamento.horaInicio} (até ${agendamento.horaFim})', textAlign: TextAlign.center),
              const SizedBox(height: 4),
              Text('Em nome de ${agendamento.clienteNome}', textAlign: TextAlign.center, style: const TextStyle(color: Colors.white70)),
              const SizedBox(height: 12),
              const Text(
                'A empresa entrará em contato pelo telefone ou e-mail informado para confirmar.',
                textAlign: TextAlign.center,
                style: TextStyle(color: Colors.white70, fontSize: 12),
              ),
              const SizedBox(height: 16),
              OutlinedButton.icon(
                key: const Key('agendar-outro'),
                onPressed: () => setState(() {
                  _sucesso = null;
                  _hora = null;
                  _erro = null;
                }),
                icon: const Icon(Icons.event_repeat),
                label: const Text('Fazer outro agendamento'),
              ),
            ],
          ),
        ),
      ],
    );
  }
}
