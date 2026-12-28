import 'package:theworldbusiness/core/telemetria.dart';

/// Evento de analytics registrado pelo teste.
class EventoRegistrado {
  EventoRegistrado(this.nome, this.parametros);

  final String nome;
  final Map<String, Object?> parametros;

  @override
  String toString() => 'EventoRegistrado($nome, $parametros)';
}

/// Erro reportado à telemetria no teste.
class ErroRegistrado {
  ErroRegistrado(this.erro, this.contexto, this.fatal);

  final Object erro;
  final String? contexto;
  final bool fatal;
}

/// Telemetria em memória: registra eventos, telas, usuários e erros para asserções.
class TelemetriaFake implements Telemetria {
  final List<EventoRegistrado> eventos = [];
  final List<String> telas = [];
  final List<String?> usuarios = [];
  final List<ErroRegistrado> erros = [];
  bool iniciado = false;

  @override
  Future<void> iniciar() async {
    iniciado = true;
  }

  @override
  Future<void> registrarEvento(String nome, [Map<String, Object?> parametros = const {}]) async {
    eventos.add(EventoRegistrado(nome, Map<String, Object?>.of(parametros)));
  }

  @override
  Future<void> definirTela(String nome) async {
    telas.add(nome);
  }

  @override
  Future<void> definirUsuario(String? usuarioId) async {
    usuarios.add(usuarioId);
  }

  @override
  Future<void> registrarErro(Object erro, StackTrace? pilha, {String? contexto, bool fatal = false}) async {
    erros.add(ErroRegistrado(erro, contexto, fatal));
  }

  /// Eventos com o nome informado, na ordem em que foram registrados.
  List<EventoRegistrado> eventosCom(String nome) => eventos.where((e) => e.nome == nome).toList();
}
