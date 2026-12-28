import 'dart:async';

import 'package:theworldbusiness/core/links_profundos.dart';
import 'package:theworldbusiness/core/push.dart';

/// Fonte de deep links controlada pelo teste.
class FonteLinksFake implements FonteLinks {
  FonteLinksFake({this.inicial});

  final Uri? inicial;
  final _links = StreamController<Uri>.broadcast();

  @override
  Future<Uri?> linkInicial() async => inicial;

  @override
  Stream<Uri> get links => _links.stream;

  /// Simula um deep link recebido com o app aberto.
  void abrir(Uri uri) => _links.add(uri);
}

/// Serviço de push controlado pelo teste (sem Firebase).
class ServicoPushFake implements ServicoPush {
  final _tokens = StreamController<String>.broadcast();
  final _mensagens = StreamController<MensagemPush>.broadcast();
  final _abertas = StreamController<MensagemPush>.broadcast();
  bool iniciado = false;
  bool parado = false;

  @override
  Stream<String> get tokens => _tokens.stream;

  @override
  Stream<MensagemPush> get mensagens => _mensagens.stream;

  @override
  Stream<MensagemPush> get abertas => _abertas.stream;

  @override
  Future<void> iniciar() async {
    iniciado = true;
  }

  @override
  Future<void> parar() async {
    parado = true;
    await _tokens.close();
    await _mensagens.close();
    await _abertas.close();
  }

  /// Simula a obtenção/renovação do token FCM do aparelho.
  void emitirToken(String token) => _tokens.add(token);

  /// Simula uma notificação recebida com o app aberto.
  void receber(MensagemPush mensagem) => _mensagens.add(mensagem);

  /// Simula o toque em uma notificação (abertura do app).
  void abrirNotificacao(MensagemPush mensagem) => _abertas.add(mensagem);
}
