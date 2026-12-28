import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:http/http.dart' as http;

import '../core/api.dart';
import '../core/api_cliente.dart';
import '../core/armazenamento.dart';
import '../core/modelos.dart';

/// Armazenamento de tokens (sobrescrito em `main` e nos testes).
final armazenamentoProvider = Provider<Armazenamento>((ref) {
  throw UnimplementedError('armazenamentoProvider precisa ser sobrescrito no ProviderScope');
});

/// Cliente HTTP usado pela API (sobrescrito nos testes por um MockClient).
final httpClientProvider = Provider<http.Client>((ref) {
  final cliente = http.Client();
  ref.onDispose(cliente.close);
  return cliente;
});

/// URL base da API Go (`--dart-define=API_BASE_URL=https://api.theworldbusiness.com.br`).
final apiBaseUrlProvider = Provider<String>((ref) {
  return const String.fromEnvironment('API_BASE_URL', defaultValue: 'http://localhost:8080');
});

final apiProvider = Provider<Api>((ref) {
  return Api(
    ApiCliente(
      baseUrl: ref.watch(apiBaseUrlProvider),
      httpClient: ref.watch(httpClientProvider),
      armazenamento: ref.watch(armazenamentoProvider),
    ),
  );
});

/// Estado da sessão do usuário.
class EstadoSessao {
  const EstadoSessao({this.inicializando = true, this.usuario});

  final bool inicializando;
  final Usuario? usuario;

  bool get autenticado => usuario != null;
}

/// Controla login, registro, restauração e logout.
class SessaoController extends Notifier<EstadoSessao> {
  bool _descartado = false;

  @override
  EstadoSessao build() {
    _descartado = false;
    ref.onDispose(() => _descartado = true);
    final api = ref.read(apiProvider);
    api.aoExpirarSessao = () {
      if (!_descartado) state = const EstadoSessao(inicializando: false);
    };
    Future.microtask(_restaurar);
    return const EstadoSessao();
  }

  Future<void> _restaurar() async {
    Usuario? usuario;
    try {
      usuario = await ref.read(apiProvider).restaurarSessao();
    } catch (_) {
      usuario = null;
    }
    if (_descartado) return;
    state = EstadoSessao(inicializando: false, usuario: usuario);
  }

  Future<void> entrar(String email, String senha) async {
    final usuario = await ref.read(apiProvider).entrar(email, senha);
    if (_descartado) return;
    state = EstadoSessao(inicializando: false, usuario: usuario);
  }

  Future<void> registrar(String nome, String email, String senha) async {
    final usuario = await ref.read(apiProvider).registrar(nome, email, senha);
    if (_descartado) return;
    state = EstadoSessao(inicializando: false, usuario: usuario);
  }

  Future<void> sair() async {
    await ref.read(apiProvider).sair();
    if (_descartado) return;
    state = const EstadoSessao(inicializando: false);
  }
}

final sessaoProvider = NotifierProvider<SessaoController, EstadoSessao>(SessaoController.new);

/// Empresa do usuário logado (null quando ainda não cadastrada).
final empresaProvider = FutureProvider<Empresa?>((ref) async {
  final sessao = ref.watch(sessaoProvider);
  if (!sessao.autenticado) return null;
  return ref.watch(apiProvider).obterEmpresa();
});

/// Agentes da empresa do usuário.
final agentesProvider = FutureProvider<List<Agente>>((ref) async {
  final sessao = ref.watch(sessaoProvider);
  if (!sessao.autenticado) return const [];
  return ref.watch(apiProvider).listarAgentes();
});

final agenteProvider = FutureProvider.family<Agente, String>((ref, id) {
  return ref.watch(apiProvider).obterAgente(id);
});

final catalogoProvider = FutureProvider.family<List<ItemCatalogo>, String>((ref, agenteId) {
  return ref.watch(apiProvider).listarCatalogo(agenteId);
});

final planosProvider = FutureProvider<List<Plano>>((ref) {
  return ref.watch(apiProvider).listarPlanos();
});

/// Assinatura mais recente do agente (null quando ainda não existe).
final assinaturaProvider = FutureProvider.family<Assinatura?, String>((ref, agenteId) {
  return ref.watch(apiProvider).consultarAssinatura(agenteId);
});

/// Canais do agente (widget + Meta).
final canaisProvider = FutureProvider.family<List<Canal>, String>((ref, agenteId) {
  return ref.watch(apiProvider).listarCanais(agenteId);
});
