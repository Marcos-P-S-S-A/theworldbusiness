import 'package:firebase_core/firebase_core.dart';
import 'package:flutter/foundation.dart';

String _define(String nome) => String.fromEnvironment(nome).trim();

/// Opções do Firebase informadas por `--dart-define` (funcionam em Android, iOS e web,
/// sem precisar de google-services.json). Devolve null quando faltam chaves obrigatórias.
FirebaseOptions? opcoesFirebase() {
  final apiKey = _define('FIREBASE_API_KEY');
  final appId = _define('FIREBASE_APP_ID');
  final senderId = _define('FIREBASE_MESSAGING_SENDER_ID');
  final projectId = _define('FIREBASE_PROJECT_ID');
  if (apiKey.isEmpty || appId.isEmpty || senderId.isEmpty || projectId.isEmpty) return null;
  final measurementId = _define('FIREBASE_MEASUREMENT_ID');
  final storageBucket = _define('FIREBASE_STORAGE_BUCKET');
  return FirebaseOptions(
    apiKey: apiKey,
    appId: appId,
    messagingSenderId: senderId,
    projectId: projectId,
    measurementId: measurementId.isEmpty ? null : measurementId,
    storageBucket: storageBucket.isEmpty ? null : storageBucket,
  );
}

/// VAPID key do Web Push (usada só no navegador; vazia = push desligado no web).
String vapidKeyWeb() => _define('FIREBASE_VAPID_KEY');

Future<bool>? _inicializacao;

/// Inicializa o Firebase uma única vez (quando as chaves estão configuradas).
/// Devolve true se o Firebase estiver disponível; nunca lança.
Future<bool> inicializarFirebase() {
  _inicializacao ??= _fazerInicializacao();
  return _inicializacao!;
}

Future<bool> _fazerInicializacao() async {
  try {
    final opcoes = opcoesFirebase();
    if (opcoes == null) {
      debugPrint(
        'Firebase desligado: defina FIREBASE_API_KEY, FIREBASE_APP_ID, FIREBASE_MESSAGING_SENDER_ID e FIREBASE_PROJECT_ID via --dart-define.',
      );
      return false;
    }
    if (Firebase.apps.isEmpty) {
      await Firebase.initializeApp(options: opcoes);
    }
    return true;
  } catch (erro) {
    debugPrint('Firebase indisponível: $erro');
    return false;
  }
}
