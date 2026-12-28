import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:http/http.dart' as http;

import '../core/api.dart';
import '../core/api_cliente.dart';
import '../core/armazenamento.dart';
import '../core/links_profundos.dart';
import '../core/modelos.dart';
import '../core/push.dart';
import '../core/telemetria.dart';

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

/// Fonte de deep links do sistema (sobrescrita nos testes por um stream controlado).
final fonteLinksProvider = Provider<FonteLinks>((ref) => FonteLinksAppLinks());

/// Serviço de notificações push (FCM; sobrescrito nos testes por um fake).
final servicoPushProvider = Provider<ServicoPush>((ref) {
  final servico = ServicoPushFirebase();
  ref.onDispose(() {
    servico.parar();
  });
  return servico;
});

/// Telemetria: eventos/telas (Firebase Analytics/GA4) e erros (Crashlytics).
/// Nos testes é sobrescrita por um fake que registra os eventos em memória.
final telemetriaProvider = Provider<Telemetria>((ref) => telemetriaGlobal);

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
    if (usuario != null) await ref.read(telemetriaProvider).definirUsuario(usuario.id);
  }

  Future<void> entrar(String email, String senha) async {
    final usuario = await ref.read(apiProvider).entrar(email, senha);
    if (_descartado) return;
    state = EstadoSessao(inicializando: false, usuario: usuario);
    final telemetria = ref.read(telemetriaProvider);
    await telemetria.definirUsuario(usuario.id);
    await telemetria.registrarEvento(Eventos.login, {'metodo': 'email'});
  }

  Future<void> registrar(String nome, String email, String senha) async {
    final usuario = await ref.read(apiProvider).registrar(nome, email, senha);
    if (_descartado) return;
    state = EstadoSessao(inicializando: false, usuario: usuario);
    final telemetria = ref.read(telemetriaProvider);
    await telemetria.definirUsuario(usuario.id);
    await telemetria.registrarEvento(Eventos.cadastro, {'metodo': 'email'});
  }

  Future<void> sair() async {
    await ref.read(apiProvider).sair();
    if (_descartado) return;
    state = const EstadoSessao(inicializando: false);
    final telemetria = ref.read(telemetriaProvider);
    await telemetria.registrarEvento(Eventos.logout);
    await telemetria.definirUsuario(null);
  }

  /// Exclui a conta do usuário logado (a API exige a senha atual e cancela antes as
  /// assinaturas recorrentes). Em caso de erro do servidor a sessão continua ativa.
  Future<void> excluirConta(String senha) async {
    await ref.read(apiProvider).excluirConta(senha);
    if (_descartado) return;
    state = const EstadoSessao(inicializando: false);
    final telemetria = ref.read(telemetriaProvider);
    await telemetria.registrarEvento(Eventos.excluirConta);
    await telemetria.definirUsuario(null);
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

// ---------------------------------------------------------------------------
// Experiência do cliente (API pública do widget)
// ---------------------------------------------------------------------------

/// Vitrine pública do agente dono da chave do widget.
final vitrineProvider = FutureProvider.family<Vitrine, String>((ref, chave) {
  return ref.watch(apiProvider).abrirVitrine(chave);
});

/// Consulta de horários livres (chave do widget + item + data AAAA-MM-DD).
typedef ConsultaHorarios = ({String chave, String itemId, String data});

final disponibilidadeProvider = FutureProvider.family<Disponibilidade, ConsultaHorarios>((ref, consulta) {
  return ref.watch(apiProvider).horariosWidget(consulta.chave, consulta.itemId, consulta.data);
});

/// Identificador anônimo do visitante (persistido por chave de widget) usado no chat.
final contatoClienteProvider = FutureProvider.family<String, String>((ref, chave) async {
  final armazenamento = ref.watch(armazenamentoProvider);
  final chaveArmazenamento = 'cliente_contato:$chave';
  final existente = await armazenamento.ler(chaveArmazenamento);
  if (existente != null && existente.isNotEmpty) return existente;
  final agora = DateTime.now();
  final contato = 'app-${agora.millisecondsSinceEpoch.toRadixString(36)}${agora.microsecond % 1000}';
  await armazenamento.gravar(chaveArmazenamento, contato);
  return contato;
});
