import 'dart:async';

import 'package:firebase_messaging/firebase_messaging.dart';
import 'package:flutter/foundation.dart';

import 'firebase.dart';

/// Notificação push recebida (título, corpo e rota interna opcional).
class MensagemPush {
  const MensagemPush({this.titulo, this.corpo, this.rota});

  final String? titulo;
  final String? corpo;
  final String? rota;

  String get texto => [titulo ?? '', corpo ?? ''].map((t) => t.trim()).where((t) => t.isNotEmpty).join('\n');
}

/// Fonte de notificações push do app (Firebase Cloud Messaging em produção; fake nos testes).
abstract class ServicoPush {
  /// Tokens do aparelho/navegador (inicial e renovações).
  Stream<String> get tokens;

  /// Mensagens recebidas com o app aberto (exibir aviso na tela).
  Stream<MensagemPush> get mensagens;

  /// Mensagens tocadas/que abriram o app (navegar para a rota).
  Stream<MensagemPush> get abertas;

  /// Inicia o serviço (pede permissão, obtém o token e escuta as mensagens).
  Future<void> iniciar();

  /// Encerra as assinaturas (descarte do provider).
  Future<void> parar();
}

/// Plataforma atual no formato aceito por `POST /v1/dispositivos`.
String plataformaAtual() {
  if (kIsWeb) return 'web';
  switch (defaultTargetPlatform) {
    case TargetPlatform.android:
      return 'android';
    case TargetPlatform.iOS:
      return 'ios';
    default:
      return 'web';
  }
}

/// Implementação com Firebase Cloud Messaging.
///
/// As opções do Firebase vêm de `--dart-define` (FIREBASE_API_KEY, FIREBASE_APP_ID,
/// FIREBASE_MESSAGING_SENDER_ID, FIREBASE_PROJECT_ID e, no web, FIREBASE_VAPID_KEY).
/// Sem essas chaves (ou sem permissão/rede) o serviço apenas registra um aviso e o
/// app continua funcionando sem push.
class ServicoPushFirebase implements ServicoPush {
  final _tokens = StreamController<String>.broadcast();
  final _mensagens = StreamController<MensagemPush>.broadcast();
  final _abertas = StreamController<MensagemPush>.broadcast();
  final List<StreamSubscription<dynamic>> _assinaturas = [];

  bool _iniciado = false;
  bool _parado = false;

  @override
  Stream<String> get tokens => _tokens.stream;

  @override
  Stream<MensagemPush> get mensagens => _mensagens.stream;

  @override
  Stream<MensagemPush> get abertas => _abertas.stream;

  @override
  Future<void> iniciar() async {
    if (_iniciado || _parado) return;
    _iniciado = true;
    try {
      final pronto = await inicializarFirebase();
      if (!pronto) return;
      final mensageria = FirebaseMessaging.instance;
      await mensageria.requestPermission(alert: true, badge: true, sound: true);
      await mensageria.setForegroundNotificationPresentationOptions(alert: true, badge: true, sound: true);

      _assinaturas.add(FirebaseMessaging.onMessage.listen((mensagem) => _mensagens.add(_converter(mensagem))));
      _assinaturas.add(FirebaseMessaging.onMessageOpenedApp.listen((mensagem) => _abertas.add(_converter(mensagem))));

      final inicial = await mensageria.getInitialMessage();
      if (inicial != null) _abertas.add(_converter(inicial));

      // Registro por Firebase Installation ID (API atual do firebase_messaging):
      // onRegistered emite o identificador que o backend usa para enviar push.
      final vapid = vapidKeyWeb();
      if (kIsWeb && vapid.isEmpty) {
        debugPrint('Push web desligado: defina FIREBASE_VAPID_KEY via --dart-define.');
        return;
      }
      _assinaturas.add(mensageria.onRegistered.listen((id) {
        if (id.isNotEmpty) _tokens.add(id);
      }));
      await mensageria.register(vapidKey: kIsWeb ? vapid : null);
    } catch (erro) {
      debugPrint('Push indisponível (Firebase não configurado ou sem permissão): $erro');
    }
  }

  MensagemPush _converter(RemoteMessage mensagem) {
    return MensagemPush(
      titulo: mensagem.notification?.title ?? mensagem.data['titulo']?.toString(),
      corpo: mensagem.notification?.body ?? mensagem.data['corpo']?.toString(),
      rota: (mensagem.data['rota'] ?? '').toString(),
    );
  }

  @override
  Future<void> parar() async {
    if (_parado) return;
    _parado = true;
    for (final assinatura in _assinaturas) {
      await assinatura.cancel();
    }
    _assinaturas.clear();
    await _tokens.close();
    await _mensagens.close();
    await _abertas.close();
  }
}
