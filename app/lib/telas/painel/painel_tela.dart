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

/// Painel do empresário: dados da empresa, lista de agentes e ações rápidas.
class PainelTela extends ConsumerStatefulWidget {
  const PainelTela({super.key});

  @override
  ConsumerState<PainelTela> createState() => _PainelTelaState();
}

class _PainelTelaState extends ConsumerState<PainelTela> {
  String? _ocupadoId;
  bool _criando = false;

  Future<void> _recarregar() async {
    ref.invalidate(empresaProvider);
    ref.invalidate(agentesProvider);
    try {
      await ref.read(agentesProvider.future);
    } catch (_) {
      // O erro aparece no próprio corpo da tela.
    }
  }

  Future<void> _abrirWizard(Agente agente) async {
    await context.push('/agentes/${agente.id}/wizard');
    if (!mounted) return;
    ref.invalidate(agentesProvider);
    ref.invalidate(agenteProvider(agente.id));
    ref.invalidate(assinaturaProvider(agente.id));
    ref.invalidate(canaisProvider(agente.id));
  }

  Future<void> _novoAgente() async {
    if (_criando) return;
    setState(() => _criando = true);
    try {
      final agente = await ref.read(apiProvider).criarAgente(
            EntradaAgente(nome: 'Novo agente', regras: Regras.inicial()),
          );
      ref.invalidate(agentesProvider);
      ref.read(telemetriaProvider).registrarEvento(Eventos.criarAgente);
      if (!mounted) return;
      await _abrirWizard(agente);
    } on ApiException catch (erro) {
      if (mounted) mostrarMensagem(context, erro.mensagemAmigavel, erro: true);
    } catch (_) {
      if (mounted) mostrarMensagem(context, 'Não foi possível criar o agente. Tente novamente.', erro: true);
    } finally {
      if (mounted) setState(() => _criando = false);
    }
  }

  Future<void> _alternarPublicacao(Agente agente, bool publicar) async {
    setState(() => _ocupadoId = agente.id);
    try {
      if (publicar) {
        await ref.read(apiProvider).publicarAgente(agente.id);
      } else {
        await ref.read(apiProvider).despublicarAgente(agente.id);
      }
      ref.invalidate(agentesProvider);
      ref.invalidate(agenteProvider(agente.id));
      ref.read(telemetriaProvider).registrarEvento(
        publicar ? Eventos.publicarAgente : Eventos.despublicarAgente,
        {'origem': 'painel'},
      );
      if (mounted) mostrarMensagem(context, publicar ? 'Agente publicado.' : 'Agente despublicado.');
    } on ApiException catch (erro) {
      if (mounted) mostrarMensagem(context, erro.mensagemAmigavel, erro: true);
    } catch (_) {
      if (mounted) mostrarMensagem(context, 'Não foi possível alterar a publicação.', erro: true);
    } finally {
      if (mounted) setState(() => _ocupadoId = null);
    }
  }

  Future<void> _excluir(Agente agente) async {
    final confirmado = await confirmar(
      context,
      titulo: 'Excluir agente',
      mensagem: 'Excluir "${agente.nome}"? As regras, o catálogo, os canais e as conversas dele serão apagados.',
      confirmarTexto: 'Excluir',
      destrutivo: true,
    );
    if (!confirmado || !mounted) return;
    setState(() => _ocupadoId = agente.id);
    try {
      await ref.read(apiProvider).excluirAgente(agente.id);
      ref.invalidate(agentesProvider);
      ref.read(telemetriaProvider).registrarEvento(Eventos.excluirAgente);
      if (mounted) mostrarMensagem(context, 'Agente excluído.');
    } on ApiException catch (erro) {
      if (mounted) mostrarMensagem(context, erro.mensagemAmigavel, erro: true);
    } catch (_) {
      if (mounted) mostrarMensagem(context, 'Não foi possível excluir o agente.', erro: true);
    } finally {
      if (mounted) setState(() => _ocupadoId = null);
    }
  }

  Future<void> _sair() async {
    final confirmado = await confirmar(
      context,
      titulo: 'Sair',
      mensagem: 'Deseja encerrar a sessão neste dispositivo?',
      confirmarTexto: 'Sair',
      destrutivo: true,
    );
    if (!confirmado || !mounted) return;
    await ref.read(sessaoProvider.notifier).sair();
    if (mounted) context.go('/login');
  }

  Future<void> _excluirConta() async {
    final excluida = await showDialog<bool>(
      context: context,
      builder: (_) => const _DialogoExcluirConta(),
    );
    if (excluida != true || !mounted) return;
    final mensageiro = ScaffoldMessenger.of(context);
    context.go('/login');
    mensageiro.showSnackBar(
      const SnackBar(content: Text('Conta excluída.'), behavior: SnackBarBehavior.floating),
    );
  }

  @override
  Widget build(BuildContext context) {
    final sessao = ref.watch(sessaoProvider);
    if (!sessao.autenticado) return const Redirecionar(para: '/login');

    final empresa = ref.watch(empresaProvider).value;
    final agentes = ref.watch(agentesProvider);

    return Scaffold(
      appBar: AppBar(
        title: const Text('Painel do empresário'),
        actions: [
          IconButton(
            tooltip: 'Minha empresa',
            icon: const Icon(Icons.storefront_outlined),
            onPressed: () => context.push('/empresa'),
          ),
          IconButton(
            key: const Key('painel-sair'),
            tooltip: 'Sair',
            icon: const Icon(Icons.logout),
            onPressed: _sair,
          ),
        ],
      ),
      floatingActionButton: FloatingActionButton.extended(
        key: const Key('painel-novo-agente'),
        onPressed: _criando ? null : _novoAgente,
        icon: _criando
            ? const SizedBox(height: 18, width: 18, child: CircularProgressIndicator(strokeWidth: 2))
            : const Icon(Icons.add),
        label: const Text('Novo agente'),
      ),
      body: RefreshIndicator(
        onRefresh: _recarregar,
        child: ListView(
          padding: const EdgeInsets.fromLTRB(16, 12, 16, 96),
          physics: const AlwaysScrollableScrollPhysics(),
          children: [
            CartaoApp(
              child: Row(
                children: [
                  const CircleAvatar(
                    backgroundColor: Color(0xFF1E293B),
                    child: Icon(Icons.business_outlined, color: corMarca),
                  ),
                  const SizedBox(width: 12),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          empresa?.nome.isNotEmpty == true ? empresa!.nome : 'Minha empresa',
                          style: Theme.of(context).textTheme.titleMedium?.copyWith(fontWeight: FontWeight.w700),
                        ),
                        const SizedBox(height: 2),
                        Text(
                          empresa == null ? 'Cadastre sua empresa para começar' : '${empresa.segmentoCnae} · ${empresa.estado}',
                          style: Theme.of(context).textTheme.bodySmall?.copyWith(color: Colors.white70),
                        ),
                      ],
                    ),
                  ),
                  TextButton(
                    onPressed: () => context.push('/empresa'),
                    child: const Text('Editar empresa'),
                  ),
                ],
              ),
            ),
            const TituloSecao('Seus agentes', subtitulo: 'Abra um agente para treinar no wizard de 9 passos.'),
            ...agentes.when(
              loading: () => const [
                Padding(
                  padding: EdgeInsets.symmetric(vertical: 32),
                  child: Center(child: CircularProgressIndicator()),
                ),
              ],
              error: (erro, _) => [
                CartaoApp(
                  child: Column(
                    children: [
                      const Icon(Icons.error_outline, color: corPerigo, size: 36),
                      const SizedBox(height: 8),
                      Text(mensagemDeErro(erro), textAlign: TextAlign.center),
                      const SizedBox(height: 12),
                      OutlinedButton.icon(
                        onPressed: () => ref.invalidate(agentesProvider),
                        icon: const Icon(Icons.refresh),
                        label: const Text('Tentar novamente'),
                      ),
                    ],
                  ),
                ),
              ],
              data: (lista) {
                if (lista.isEmpty) {
                  return [
                    CartaoApp(
                      child: Column(
                        children: [
                          const Icon(Icons.smart_toy_outlined, size: 44, color: corMarca),
                          const SizedBox(height: 10),
                          Text(
                            'Você ainda não tem agentes.',
                            style: Theme.of(context).textTheme.titleMedium?.copyWith(fontWeight: FontWeight.w600),
                          ),
                          const SizedBox(height: 4),
                          const Text(
                            'Crie o primeiro agente para configurar o atendimento, o catálogo e os canais.',
                            textAlign: TextAlign.center,
                          ),
                          const SizedBox(height: 14),
                          FilledButton.icon(
                            key: const Key('painel-criar-primeiro-agente'),
                            onPressed: _criando ? null : _novoAgente,
                            icon: const Icon(Icons.add),
                            label: const Text('Criar meu primeiro agente'),
                          ),
                        ],
                      ),
                    ),
                  ];
                }
                return lista.map(_cartaoAgente).toList();
              },
            ),
            const SizedBox(height: 8),
            Center(
              child: TextButton.icon(
                key: const Key('painel-excluir-conta'),
                onPressed: _excluirConta,
                icon: const Icon(Icons.delete_forever_outlined, size: 18),
                label: const Text('Excluir minha conta'),
                style: TextButton.styleFrom(foregroundColor: corPerigo),
              ),
            ),
          ],
        ),
      ),
    );
  }

  Widget _cartaoAgente(Agente agente) {
    final ocupado = _ocupadoId == agente.id;
    final cor = corStatusAgente(agente.status);
    return CartaoApp(
      key: Key('agente-${agente.id}'),
      padding: EdgeInsets.zero,
      child: ListTile(
        contentPadding: const EdgeInsets.fromLTRB(16, 10, 8, 10),
        onTap: ocupado ? null : () => _abrirWizard(agente),
        title: Row(
          children: [
            Expanded(
              child: Text(
                agente.nome,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: const TextStyle(fontWeight: FontWeight.w700),
              ),
            ),
            const SizedBox(width: 8),
            ChipStatus(rotulo: rotulosStatusAgente[agente.status] ?? agente.status, cor: cor),
          ],
        ),
        subtitle: Padding(
          padding: const EdgeInsets.only(top: 6),
          child: Text(
            agente.apresentacao.trim().isEmpty ? 'Sem apresentação — abra o wizard para treinar o agente.' : agente.apresentacao.trim(),
            maxLines: 2,
            overflow: TextOverflow.ellipsis,
            style: const TextStyle(color: Colors.white70),
          ),
        ),
        trailing: ocupado
            ? const Padding(
                padding: EdgeInsets.all(12),
                child: SizedBox(height: 20, width: 20, child: CircularProgressIndicator(strokeWidth: 2)),
              )
            : PopupMenuButton<String>(
                tooltip: 'Ações do agente',
                onSelected: (acao) {
                  switch (acao) {
                    case 'publicar':
                      _alternarPublicacao(agente, true);
                    case 'despublicar':
                      _alternarPublicacao(agente, false);
                    case 'excluir':
                      _excluir(agente);
                  }
                },
                itemBuilder: (_) => [
                  if (agente.publicado)
                    const PopupMenuItem(value: 'despublicar', child: Text('Despublicar'))
                  else
                    const PopupMenuItem(value: 'publicar', child: Text('Publicar')),
                  const PopupMenuItem(value: 'excluir', child: Text('Excluir')),
                ],
              ),
      ),
    );
  }
}

/// Diálogo de exclusão da conta: explica o que será apagado e pede a senha atual.
/// Devolve `true` quando o servidor confirma a exclusão.
class _DialogoExcluirConta extends ConsumerStatefulWidget {
  const _DialogoExcluirConta();

  @override
  ConsumerState<_DialogoExcluirConta> createState() => _DialogoExcluirContaState();
}

class _DialogoExcluirContaState extends ConsumerState<_DialogoExcluirConta> {
  final _senha = TextEditingController();
  bool _enviando = false;
  String? _erro;

  @override
  void dispose() {
    _senha.dispose();
    super.dispose();
  }

  Future<void> _confirmar() async {
    if (_enviando) return;
    final senha = _senha.text;
    if (senha.trim().isEmpty) {
      setState(() => _erro = 'Informe sua senha para confirmar a exclusão.');
      return;
    }
    setState(() {
      _enviando = true;
      _erro = null;
    });
    try {
      await ref.read(sessaoProvider.notifier).excluirConta(senha);
      if (mounted) Navigator.of(context).pop(true);
    } on ApiException catch (erro) {
      if (mounted) {
        setState(() {
          _erro = erro.campos['senha'] ?? erro.mensagemAmigavel;
          _enviando = false;
        });
      }
    } catch (_) {
      if (mounted) {
        setState(() {
          _erro = 'Não foi possível excluir a conta. Tente novamente.';
          _enviando = false;
        });
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    return AlertDialog(
      title: const Text('Excluir minha conta'),
      content: SingleChildScrollView(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            const Text(
              'Esta ação é permanente. Serão apagados sua empresa, agentes, catálogo, canais, '
              'conversas, agendamentos, assinaturas e notificações. Assinaturas recorrentes são '
              'canceladas. Não é possível desfazer.',
            ),
            const SizedBox(height: 14),
            TextField(
              key: const Key('excluir-conta-senha'),
              controller: _senha,
              obscureText: true,
              autofocus: true,
              enabled: !_enviando,
              decoration: InputDecoration(
                labelText: 'Sua senha atual',
                errorText: _erro,
              ),
              onSubmitted: (_) => _confirmar(),
            ),
          ],
        ),
      ),
      actions: [
        TextButton(
          key: const Key('excluir-conta-cancelar'),
          onPressed: _enviando ? null : () => Navigator.of(context).pop(false),
          child: const Text('Cancelar'),
        ),
        FilledButton(
          key: const Key('excluir-conta-confirmar'),
          style: FilledButton.styleFrom(backgroundColor: corPerigo),
          onPressed: _enviando ? null : _confirmar,
          child: _enviando
              ? const SizedBox(height: 18, width: 18, child: CircularProgressIndicator(strokeWidth: 2))
              : const Text('Excluir conta'),
        ),
      ],
    );
  }
}
