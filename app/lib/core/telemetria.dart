import 'dart:async';

import 'package:firebase_analytics/firebase_analytics.dart';
import 'package:firebase_crashlytics/firebase_crashlytics.dart';
import 'package:flutter/foundation.dart';
import 'package:material_ui/material_ui.dart';

import 'firebase.dart';

/// Catálogo de eventos de analytics do app (nomes em snake_case aceitos pelo GA4).
abstract final class Eventos {
  static const login = 'login';
  static const cadastro = 'sign_up';
  static const logout = 'logout';
  static const excluirConta = 'excluir_conta';
  static const criarAgente = 'criar_agente';
  static const salvarAgente = 'salvar_agente';
  static const excluirAgente = 'excluir_agente';
  static const publicarAgente = 'publicar_agente';
  static const despublicarAgente = 'despublicar_agente';
  static const salvarItemCatalogo = 'salvar_item_catalogo';
  static const mensagemTeste = 'mensagem_teste';
  static const iniciarAssinatura = 'iniciar_assinatura';
  static const cancelarAssinatura = 'cancelar_assinatura';
  static const conectarMeta = 'conectar_meta';
  static const abrirCliente = 'abrir_cliente';
  static const mensagemCliente = 'mensagem_cliente';
  static const agendarHorario = 'agendar_horario';
  static const deepLinkAberto = 'deep_link_aberto';
  static const notificacaoAberta = 'notificacao_aberta';
  static const erroApp = 'erro_app';
}

/// Serviço de telemetria do app: eventos e telas (Firebase Analytics/GA4) e erros (Crashlytics).
abstract class Telemetria {
  /// Inicializa os SDKs (idempotente). Sem Firebase configurado vira no-op.
  Future<void> iniciar();

  /// Registra um evento de negócio (ex.: `login`, `agendar_horario`).
  Future<void> registrarEvento(String nome, [Map<String, Object?> parametros = const {}]);

  /// Registra a visualização de uma tela (`screen_view`).
  Future<void> definirTela(String nome);

  /// Define (ou limpa, com null) o usuário pseudônimo da sessão.
  Future<void> definirUsuario(String? usuarioId);

  /// Reporta um erro ao Crashlytics (ou, como fallback, um evento `erro_app`).
  Future<void> registrarErro(Object erro, StackTrace? pilha, {String? contexto, bool fatal = false});
}

/// Implementação com Firebase Analytics (GA4) e Crashlytics.
///
/// Sem as chaves do Firebase (`--dart-define=FIREBASE_*`) ou em plataformas sem
/// suporte (Crashlytics não existe no web) o serviço vira um no-op silencioso e
/// nunca derruba o app.
class TelemetriaFirebase implements Telemetria {
  bool _pronto = false;
  bool _iniciado = false;

  @override
  Future<void> iniciar() async {
    if (_iniciado) return;
    _iniciado = true;
    _pronto = await inicializarFirebase();
    if (!_pronto) return;
    try {
      await FirebaseAnalytics.instance.setAnalyticsCollectionEnabled(true);
    } catch (erro) {
      debugPrint('Analytics indisponível: $erro');
    }
    if (!kIsWeb) {
      try {
        await FirebaseCrashlytics.instance.setCrashlyticsCollectionEnabled(true);
      } catch (erro) {
        debugPrint('Crashlytics indisponível: $erro');
      }
    }
  }

  /// Converte os parâmetros para os tipos aceitos pelo Firebase Analytics:
  /// descarta nulos, mantém `num`/`String` e converte o restante em texto.
  @visibleForTesting
  static Map<String, Object> limparParametros(Map<String, Object?> parametros) {
    final limpos = <String, Object>{};
    parametros.forEach((chave, valor) {
      if (valor == null) return;
      limpos[chave] = (valor is num || valor is String) ? valor : valor.toString();
    });
    return limpos;
  }

  @override
  Future<void> registrarEvento(String nome, [Map<String, Object?> parametros = const {}]) async {
    if (!_pronto) return;
    try {
      await FirebaseAnalytics.instance.logEvent(name: nome, parameters: limparParametros(parametros));
    } catch (erro) {
      debugPrint('Falha ao registrar evento "$nome": $erro');
    }
  }

  @override
  Future<void> definirTela(String nome) async {
    if (!_pronto || nome.isEmpty) return;
    try {
      await FirebaseAnalytics.instance.logScreenView(screenName: nome, screenClass: nome);
    } catch (erro) {
      debugPrint('Falha ao registrar tela "$nome": $erro');
    }
  }

  @override
  Future<void> definirUsuario(String? usuarioId) async {
    if (!_pronto) return;
    try {
      await FirebaseAnalytics.instance.setUserId(id: usuarioId);
      if (!kIsWeb) await FirebaseCrashlytics.instance.setUserIdentifier(usuarioId ?? '');
    } catch (erro) {
      debugPrint('Falha ao definir usuário na telemetria: $erro');
    }
  }

  @override
  Future<void> registrarErro(Object erro, StackTrace? pilha, {String? contexto, bool fatal = false}) async {
    if (_pronto && !kIsWeb) {
      try {
        await FirebaseCrashlytics.instance.recordError(
          erro,
          pilha,
          reason: contexto ?? 'erro no app',
          fatal: fatal,
          printDetails: false,
        );
        return;
      } catch (_) {
        // Sem Crashlytics disponível: cai no evento de analytics abaixo.
      }
    }
    if (!_pronto) return;
    try {
      final mensagem = erro.toString();
      await FirebaseAnalytics.instance.logEvent(
        name: Eventos.erroApp,
        parameters: {
          'contexto': contexto ?? 'app',
          'tipo': erro.runtimeType.toString(),
          'mensagem': mensagem.length > 100 ? mensagem.substring(0, 100) : mensagem,
          'fatal': fatal ? 'sim' : 'nao',
        },
      );
    } catch (_) {
      // Telemetria nunca pode derrubar o app.
    }
  }
}

/// Instância global usada pelos capturadores de erro do processo e pelo provider.
final TelemetriaFirebase telemetriaGlobal = TelemetriaFirebase();

/// Liga os capturadores globais de erro (framework Flutter e erros assíncronos
/// não tratados) à telemetria — chamar em `main` depois de `iniciar()`.
void configurarCapturaDeErros(Telemetria telemetria) {
  final anterior = FlutterError.onError;
  FlutterError.onError = (detalhes) {
    anterior?.call(detalhes);
    telemetria.registrarErro(
      detalhes.exception,
      detalhes.stack,
      contexto: 'flutter:${detalhes.library ?? 'app'}',
      fatal: true,
    );
  };
  PlatformDispatcher.instance.onError = (erro, pilha) {
    telemetria.registrarErro(erro, pilha, contexto: 'assincrono', fatal: true);
    return true;
  };
}

/// Observador do Navigator (go_router) que registra a tela atual no analytics.
class ObservadorRotasTelemetria extends NavigatorObserver {
  ObservadorRotasTelemetria(this.telemetria);

  final Telemetria telemetria;

  void _registrar(Route<dynamic>? rota) {
    final nome = rota?.settings.name;
    if (nome == null || nome.isEmpty) return;
    Future.microtask(() => telemetria.definirTela(nome));
  }

  @override
  void didPush(Route<dynamic> route, Route<dynamic>? previousRoute) => _registrar(route);

  @override
  void didReplace({Route<dynamic>? newRoute, Route<dynamic>? oldRoute}) => _registrar(newRoute);

  @override
  void didPop(Route<dynamic> route, Route<dynamic>? previousRoute) => _registrar(previousRoute);
}
