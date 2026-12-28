import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../core/erros.dart';
import '../../core/modelos.dart';
import '../../core/rotulos.dart';
import '../../core/telemetria.dart';
import '../../estado/providers.dart';
import '../../tema.dart';
import '../comuns.dart';
import '../empresa/empresa_tela.dart';
import 'passo_ativar.dart';
import 'passo_catalogo.dart';
import 'passo_instrucoes.dart';
import 'passo_negocio.dart';
import 'passo_regras.dart';
import 'passo_teste.dart';

/// Wizard de treinamento do agente em 9 passos.
class WizardTela extends ConsumerStatefulWidget {
  const WizardTela({super.key, required this.agenteId});

  final String agenteId;

  @override
  ConsumerState<WizardTela> createState() => _WizardTelaState();
}

class _WizardTelaState extends ConsumerState<WizardTela> {
  final _formEmpresaKey = GlobalKey<FormularioEmpresaEstado>();
  final _nome = TextEditingController();
  final _apresentacao = TextEditingController();
  final _regrasLimite = TextEditingController();
  final _responsavel = TextEditingController();
  final _whatsappResp = TextEditingController();
  final _whatsappTransf = TextEditingController();

  int _etapa = 0;
  bool _inicializado = false;
  bool _salvando = false;
  Regras _regras = const Regras();
  Agente? _agenteServidor;
  Map<String, String> _errosServidor = const {};
  String? _erroGeral;

  static const _etapasQueSalvamAgente = {1, 2, 3, 5, 6};

  @override
  void dispose() {
    _nome.dispose();
    _apresentacao.dispose();
    _regrasLimite.dispose();
    _responsavel.dispose();
    _whatsappResp.dispose();
    _whatsappTransf.dispose();
    super.dispose();
  }

  void _sincronizar(Agente agente) {
    _agenteServidor = agente;
    if (_inicializado) return;
    _inicializado = true;
    _nome.text = agente.nome;
    _apresentacao.text = agente.apresentacao;
    _responsavel.text = agente.nomeResponsavel;
    _whatsappResp.text = agente.whatsappResponsavel;
    _whatsappTransf.text = agente.whatsappTransferencia;
    _regrasLimite.text = agente.regras.regrasLimite;
    _regras = agente.regras;
  }

  Future<bool> _salvarAgente() async {
    if (_salvando) return false;
    setState(() {
      _salvando = true;
      _errosServidor = const {};
      _erroGeral = null;
    });
    try {
      final resposta = await ref.read(apiProvider).atualizarAgente(
            widget.agenteId,
            EntradaAgente(
              nome: _nome.text.trim(),
              apresentacao: _apresentacao.text.trim(),
              regras: _regras.copyWith(regrasLimite: _regrasLimite.text),
              nomeResponsavel: _responsavel.text.trim(),
              whatsappResponsavel: _whatsappResp.text.trim(),
              whatsappTransferencia: _whatsappTransf.text.trim(),
            ),
          );
      if (!mounted) return true;
      setState(() {
        _agenteServidor = resposta;
        _regras = resposta.regras;
        _nome.text = resposta.nome;
        _apresentacao.text = resposta.apresentacao;
        _responsavel.text = resposta.nomeResponsavel;
        _whatsappResp.text = resposta.whatsappResponsavel;
        _whatsappTransf.text = resposta.whatsappTransferencia;
        _regrasLimite.text = resposta.regras.regrasLimite;
      });
      ref.invalidate(agentesProvider);
      ref.read(telemetriaProvider).registrarEvento(Eventos.salvarAgente, {'etapa': etapasWizard[_etapa]});
      return true;
    } on ApiException catch (erro) {
      if (mounted) {
        setState(() {
          _errosServidor = erro.campos;
          _erroGeral = erro.campos.isNotEmpty ? erro.campos.values.toSet().join(' ') : erro.mensagemAmigavel;
        });
      }
      return false;
    } catch (_) {
      if (mounted) setState(() => _erroGeral = 'Não foi possível salvar o agente. Tente novamente.');
      return false;
    } finally {
      if (mounted) setState(() => _salvando = false);
    }
  }

  Future<void> _continuar() async {
    if (_salvando) return;
    FocusScope.of(context).unfocus();
    var ok = true;
    if (_etapa == 0) {
      final estado = _formEmpresaKey.currentState;
      if (estado == null) {
        mostrarMensagem(context, 'Aguarde o carregamento dos dados da empresa.', erro: true);
        return;
      }
      ok = await estado.salvar();
    } else if (_etapasQueSalvamAgente.contains(_etapa)) {
      ok = await _salvarAgente();
    }
    if (!ok || !mounted) return;
    if (_etapa == etapasWizard.length - 1) {
      context.go('/painel');
      return;
    }
    setState(() {
      _etapa++;
      _erroGeral = null;
      _errosServidor = const {};
    });
  }

  void _voltar() {
    if (_etapa == 0 || _salvando) return;
    FocusScope.of(context).unfocus();
    setState(() {
      _etapa--;
      _erroGeral = null;
      _errosServidor = const {};
    });
  }

  void _irParaEtapa(int etapa) {
    if (_salvando || etapa == _etapa) return;
    FocusScope.of(context).unfocus();
    setState(() {
      _etapa = etapa;
      _erroGeral = null;
      _errosServidor = const {};
    });
  }

  @override
  Widget build(BuildContext context) {
    final sessao = ref.watch(sessaoProvider);
    if (!sessao.autenticado) return const Redirecionar(para: '/login');

    final agenteAsync = ref.watch(agenteProvider(widget.agenteId));
    return agenteAsync.when(
      loading: () => const TelaCarregando(mensagem: 'Carregando agente...'),
      error: (erro, _) => TelaErro(
        titulo: 'Agente',
        mensagem: mensagemDeErro(erro),
        onTentarNovamente: () => ref.invalidate(agenteProvider(widget.agenteId)),
      ),
      data: (agente) {
        _sincronizar(agente);
        return _construirTela(context);
      },
    );
  }

  Widget _construirTela(BuildContext context) {
    final tema = Theme.of(context);
    final ultima = _etapa == etapasWizard.length - 1;
    final rotuloAcao = ultima
        ? 'Concluir'
        : (_etapa == 4 || _etapa == 7)
            ? 'Continuar'
            : 'Salvar e continuar';
    return Scaffold(
      appBar: AppBar(
        title: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(_agenteServidor?.nome.isNotEmpty == true ? _agenteServidor!.nome : 'Agente', maxLines: 1, overflow: TextOverflow.ellipsis),
            Text(
              'Passo ${_etapa + 1} de ${etapasWizard.length} · ${etapasWizard[_etapa]}',
              style: tema.textTheme.bodySmall?.copyWith(color: Colors.white70),
            ),
          ],
        ),
      ),
      body: SafeArea(
        bottom: false,
        child: Column(
          children: [
            LinearProgressIndicator(value: (_etapa + 1) / etapasWizard.length, minHeight: 3, backgroundColor: Colors.white10),
            SizedBox(
              height: 52,
              child: ListView.separated(
                scrollDirection: Axis.horizontal,
                padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
                itemCount: etapasWizard.length,
                separatorBuilder: (_, _) => const SizedBox(width: 6),
                itemBuilder: (_, indice) => ChoiceChip(
                  label: Text('${indice + 1}. ${etapasWizard[indice]}'),
                  selected: indice == _etapa,
                  onSelected: (_) => _irParaEtapa(indice),
                ),
              ),
            ),
            Expanded(
              child: _etapa == 7
                  ? Padding(
                      padding: const EdgeInsets.fromLTRB(16, 0, 16, 0),
                      child: PassoTeste(agenteId: widget.agenteId, nomeAgente: _agenteServidor?.nome ?? ''),
                    )
                  : SingleChildScrollView(
                      padding: const EdgeInsets.fromLTRB(16, 4, 16, 16),
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.stretch,
                        children: [
                          if (_erroGeral != null) AvisoErro(mensagem: _erroGeral!),
                          _conteudoEtapa(),
                        ],
                      ),
                    ),
            ),
            Container(
              padding: const EdgeInsets.fromLTRB(16, 10, 16, 10),
              decoration: const BoxDecoration(
                color: corFundo,
                border: Border(top: BorderSide(color: Colors.white10)),
              ),
              child: SafeArea(
                top: false,
                child: Row(
                  children: [
                    if (_etapa > 0) ...[
                      Expanded(
                        child: OutlinedButton(
                          key: const Key('wizard-voltar'),
                          onPressed: _salvando ? null : _voltar,
                          child: const Text('Voltar'),
                        ),
                      ),
                      const SizedBox(width: 12),
                    ],
                    Expanded(
                      flex: 2,
                      child: FilledButton(
                        key: const Key('wizard-continuar'),
                        onPressed: _salvando ? null : _continuar,
                        child: _salvando
                            ? const SizedBox(height: 20, width: 20, child: CircularProgressIndicator(strokeWidth: 2))
                            : Text(rotuloAcao),
                      ),
                    ),
                  ],
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }

  Widget _conteudoEtapa() {
    switch (_etapa) {
      case 0:
        return PassoNegocio(chaveFormulario: _formEmpresaKey);
      case 1:
        return _passoAgente();
      case 2:
        return PassoAtendimento(
          regras: _regras,
          onChanged: (novas) => setState(() => _regras = novas),
        );
      case 3:
        return PassoVendas(
          regras: _regras,
          onChanged: (novas) => setState(() => _regras = novas),
        );
      case 4:
        return PassoCatalogo(agenteId: widget.agenteId);
      case 5:
        return PassoInstrucoes(
          agenteId: widget.agenteId,
          regrasLimite: _regrasLimite,
          manualPdfNome: _agenteServidor?.manualPdfNome ?? '',
          onManualAlterado: (nome) => setState(() {
            _agenteServidor = _agenteServidor?.copyWith(manualPdfNome: nome);
          }),
        );
      case 6:
        return _passoContato();
      case 7:
        return const SizedBox.shrink();
      default:
        return PassoAtivar(agenteId: widget.agenteId);
    }
  }

  Widget _passoAgente() {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        const TituloSecao('Agente', subtitulo: 'Nome e apresentação usados na conversa com os clientes.'),
        TextField(
          key: const Key('wizard-nome'),
          controller: _nome,
          maxLength: 80,
          textInputAction: TextInputAction.next,
          decoration: InputDecoration(
            labelText: 'Nome do agente',
            hintText: 'Ex.: Bia',
            prefixIcon: const Icon(Icons.smart_toy_outlined),
            errorText: _errosServidor['nome'],
          ),
          onChanged: (_) => setState(() => _errosServidor = {..._errosServidor}..remove('nome')),
        ),
        const SizedBox(height: 8),
        TextField(
          key: const Key('wizard-apresentacao'),
          controller: _apresentacao,
          maxLength: 2000,
          minLines: 3,
          maxLines: 8,
          decoration: InputDecoration(
            labelText: 'Apresentação',
            hintText: 'Ex.: Atendimento da Barbearia do Zé. Agende seu horário e tire dúvidas sobre os serviços.',
            helperText: 'O agente se apresenta assim para os clientes.',
            alignLabelWithHint: true,
            errorText: _errosServidor['apresentacao'],
          ),
          onChanged: (_) => setState(() => _errosServidor = {..._errosServidor}..remove('apresentacao')),
        ),
      ],
    );
  }

  Widget _passoContato() {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        const TituloSecao('Contato', subtitulo: 'Quem responde quando o agente precisa chamar uma pessoa.'),
        TextField(
          key: const Key('wizard-responsavel'),
          controller: _responsavel,
          maxLength: 120,
          textInputAction: TextInputAction.next,
          decoration: InputDecoration(
            labelText: 'Nome do responsável',
            prefixIcon: const Icon(Icons.person_outline),
            errorText: _errosServidor['nome_responsavel'],
          ),
          onChanged: (_) => setState(() => _errosServidor = {..._errosServidor}..remove('nome_responsavel')),
        ),
        const SizedBox(height: 8),
        TextField(
          key: const Key('wizard-whatsapp-responsavel'),
          controller: _whatsappResp,
          keyboardType: TextInputType.phone,
          textInputAction: TextInputAction.next,
          decoration: InputDecoration(
            labelText: 'WhatsApp do responsável',
            hintText: '(11) 99999-0000',
            prefixIcon: const Icon(Icons.phone_outlined),
            errorText: _errosServidor['whatsapp_responsavel'],
          ),
          onChanged: (_) => setState(() => _errosServidor = {..._errosServidor}..remove('whatsapp_responsavel')),
        ),
        const SizedBox(height: 12),
        TextField(
          key: const Key('wizard-whatsapp-transferencia'),
          controller: _whatsappTransf,
          keyboardType: TextInputType.phone,
          textInputAction: TextInputAction.done,
          decoration: InputDecoration(
            labelText: 'WhatsApp para transferir atendimento',
            hintText: '+55 (11) 98888-7777',
            helperText: 'O agente envia o link wa.me para esse número quando precisa transferir.',
            prefixIcon: const Icon(Icons.swap_calls_outlined),
            errorText: _errosServidor['whatsapp_transferencia'],
          ),
          onChanged: (_) => setState(() => _errosServidor = {..._errosServidor}..remove('whatsapp_transferencia')),
        ),
      ],
    );
  }
}
