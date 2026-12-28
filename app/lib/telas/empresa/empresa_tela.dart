import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../core/erros.dart';
import '../../core/modelos.dart';
import '../../core/rotulos.dart';
import '../../estado/providers.dart';
import '../comuns.dart';

/// Tela "Minha empresa": cadastro inicial (onboarding) e edição.
class EmpresaTela extends ConsumerWidget {
  const EmpresaTela({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final sessao = ref.watch(sessaoProvider);
    if (!sessao.autenticado) return const Redirecionar(para: '/login');

    final empresa = ref.watch(empresaProvider);
    final podeVoltar = context.canPop();
    return empresa.when(
      loading: () => const TelaCarregando(mensagem: 'Carregando empresa...'),
      error: (erro, _) => TelaErro(
        titulo: 'Minha empresa',
        mensagem: mensagemDeErro(erro),
        onTentarNovamente: () => ref.invalidate(empresaProvider),
      ),
      data: (empresaAtual) {
        return Scaffold(
          appBar: AppBar(
            title: Text(empresaAtual == null ? 'Cadastre sua empresa' : 'Minha empresa'),
            actions: [
              if (!podeVoltar)
                IconButton(
                  tooltip: 'Sair',
                  icon: const Icon(Icons.logout),
                  onPressed: () async {
                    await ref.read(sessaoProvider.notifier).sair();
                    if (context.mounted) context.go('/login');
                  },
                ),
            ],
          ),
          body: SafeArea(
            child: SingleChildScrollView(
              padding: const EdgeInsets.all(16),
              child: Center(
                child: ConstrainedBox(
                  constraints: const BoxConstraints(maxWidth: 560),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      if (empresaAtual == null)
                        const Padding(
                          padding: EdgeInsets.only(bottom: 16),
                          child: Text(
                            'Antes de criar o agente, conte um pouco sobre o seu negócio. Esses dados ajudam o agente a atender com o contexto certo.',
                          ),
                        ),
                      FormularioEmpresa(
                        key: ValueKey('empresa-${empresaAtual?.id ?? 'nova'}'),
                        empresaInicial: empresaAtual,
                        onSalvo: (_) {
                          if (context.canPop()) {
                            context.pop();
                          } else {
                            context.go('/painel');
                          }
                        },
                      ),
                    ],
                  ),
                ),
              ),
            ),
          ),
        );
      },
    );
  }
}

/// Formulário de empresa reutilizado no onboarding, na edição e no passo 1 do wizard.
class FormularioEmpresa extends ConsumerStatefulWidget {
  const FormularioEmpresa({
    super.key,
    this.empresaInicial,
    this.onSalvo,
    this.mostrarBotao = true,
    this.textoBotao = 'Salvar empresa',
  });

  final Empresa? empresaInicial;
  final ValueChanged<Empresa>? onSalvo;
  final bool mostrarBotao;
  final String textoBotao;

  @override
  ConsumerState<FormularioEmpresa> createState() => FormularioEmpresaEstado();
}

class FormularioEmpresaEstado extends ConsumerState<FormularioEmpresa> {
  final _nome = TextEditingController();
  final _cnae = TextEditingController();
  final _municipios = TextEditingController();
  String _estado = '';
  bool _salvando = false;
  bool _tentouSalvar = false;
  Map<String, String> _errosServidor = const {};
  String? _erroGeral;

  @override
  void initState() {
    super.initState();
    final empresa = widget.empresaInicial;
    if (empresa != null) {
      _nome.text = empresa.nome;
      _cnae.text = empresa.segmentoCnae;
      _estado = empresa.estado;
      _municipios.text = empresa.municipios.join(', ');
    }
  }

  @override
  void dispose() {
    _nome.dispose();
    _cnae.dispose();
    _municipios.dispose();
    super.dispose();
  }

  String? _erroLocal(String campo) {
    if (!_tentouSalvar) return null;
    switch (campo) {
      case 'nome':
        return _nome.text.trim().isEmpty ? 'Informe o nome da empresa.' : null;
      case 'segmento_cnae':
        return _cnae.text.trim().isEmpty ? 'Informe o segmento CNAE.' : null;
      case 'estado':
        return _estado.isEmpty ? 'Selecione a UF.' : null;
    }
    return null;
  }

  String? _erroDe(String campo) => _errosServidor[campo] ?? _erroLocal(campo);

  /// Valida e salva a empresa. Devolve true quando o servidor confirmou.
  Future<bool> salvar() async {
    if (_salvando) return false;
    setState(() {
      _tentouSalvar = true;
      _errosServidor = const {};
      _erroGeral = null;
    });
    if (_erroLocal('nome') != null || _erroLocal('segmento_cnae') != null || _erroLocal('estado') != null) {
      return false;
    }
    final municipios = _municipios.text
        .split(RegExp(r'[,;]'))
        .map((m) => m.trim())
        .where((m) => m.isNotEmpty)
        .toSet()
        .toList();
    setState(() => _salvando = true);
    try {
      final empresa = await ref.read(apiProvider).salvarEmpresa(
            EntradaEmpresa(
              nome: _nome.text.trim(),
              segmentoCnae: _cnae.text.trim(),
              estado: _estado,
              municipios: municipios,
            ),
          );
      ref.invalidate(empresaProvider);
      widget.onSalvo?.call(empresa);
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
      if (mounted) setState(() => _erroGeral = 'Não foi possível salvar a empresa. Tente novamente.');
      return false;
    } finally {
      if (mounted) setState(() => _salvando = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        if (_erroGeral != null) AvisoErro(mensagem: _erroGeral!),
        TextField(
          key: const Key('empresa-nome'),
          controller: _nome,
          textInputAction: TextInputAction.next,
          decoration: InputDecoration(labelText: 'Nome da empresa', prefixIcon: const Icon(Icons.storefront_outlined), errorText: _erroDe('nome')),
          onChanged: (_) => setState(() => _errosServidor = {..._errosServidor}..remove('nome')),
        ),
        const SizedBox(height: 12),
        TextField(
          key: const Key('empresa-cnae'),
          controller: _cnae,
          textInputAction: TextInputAction.next,
          decoration: InputDecoration(
            labelText: 'Segmento CNAE',
            hintText: 'Ex.: 9602-5/01',
            helperText: 'Código CNAE da atividade (7 dígitos ou no formato dddd-d/dd).',
            prefixIcon: const Icon(Icons.category_outlined),
            errorText: _erroDe('segmento_cnae'),
          ),
          onChanged: (_) => setState(() => _errosServidor = {..._errosServidor}..remove('segmento_cnae')),
        ),
        const SizedBox(height: 12),
        InputDecorator(
          decoration: InputDecoration(labelText: 'Estado (UF)', prefixIcon: const Icon(Icons.map_outlined), errorText: _erroDe('estado')),
          child: DropdownButtonHideUnderline(
            child: DropdownButton<String>(
              key: const Key('empresa-uf'),
              value: _estado.isEmpty ? null : _estado,
              isExpanded: true,
              hint: const Text('Selecione a UF'),
              items: ufs.map((uf) => DropdownMenuItem(value: uf, child: Text(uf))).toList(),
              onChanged: (valor) {
                setState(() {
                  _estado = valor ?? '';
                  _errosServidor = {..._errosServidor}..remove('estado');
                });
              },
            ),
          ),
        ),
        const SizedBox(height: 12),
        TextField(
          key: const Key('empresa-municipios'),
          controller: _municipios,
          decoration: InputDecoration(
            labelText: 'Municípios atendidos (opcional)',
            hintText: 'Ex.: São Paulo, Campinas',
            helperText: 'Separe por vírgula.',
            prefixIcon: const Icon(Icons.location_city_outlined),
            errorText: _errosServidor['municipios'],
          ),
        ),
        if (widget.mostrarBotao) ...[
          const SizedBox(height: 20),
          FilledButton(
            key: const Key('empresa-salvar'),
            onPressed: _salvando ? null : salvar,
            child: _salvando
                ? const SizedBox(height: 20, width: 20, child: CircularProgressIndicator(strokeWidth: 2))
                : Text(widget.textoBotao),
          ),
        ],
      ],
    );
  }
}
