import 'dart:convert';

import 'package:http/http.dart' as http;

import 'armazenamento.dart';
import 'erros.dart';

/// Cliente HTTP da API Go do TheWorldBusiness.
///
/// Cuida do Bearer token, da renovação automática em 401 (refresh rotativo),
/// do envelope de erro e do envio de arquivos (multipart).
class ApiCliente {
  ApiCliente({
    required String baseUrl,
    required http.Client httpClient,
    required this.armazenamento,
  })  : _baseUrl = baseUrl.endsWith('/') ? baseUrl.substring(0, baseUrl.length - 1) : baseUrl,
        _http = httpClient;

  static const chaveAccess = 'access_token';
  static const chaveRefresh = 'refresh_token';

  final String _baseUrl;
  final http.Client _http;
  final Armazenamento armazenamento;

  String? _accessToken;
  String? _refreshToken;
  Future<bool>? _renovacaoEmAndamento;

  /// Chamado quando a sessão expira e não é possível renová-la (401).
  void Function()? aoExpirarSessao;

  String? get accessToken => _accessToken;
  String? get refreshToken => _refreshToken;
  bool get temRefreshToken => (_refreshToken ?? '').isNotEmpty;

  /// Carrega os tokens persistidos e devolve o refresh token (ou o access token).
  Future<String?> carregarTokens() async {
    _accessToken = await armazenamento.ler(chaveAccess);
    _refreshToken = await armazenamento.ler(chaveRefresh);
    if ((_refreshToken ?? '').isNotEmpty) return _refreshToken;
    return _accessToken;
  }

  /// Guarda (ou remove, quando nulos) os tokens da sessão.
  Future<void> definirTokens(String? accessToken, String? refreshToken) async {
    _accessToken = (accessToken ?? '').isEmpty ? null : accessToken;
    _refreshToken = (refreshToken ?? '').isEmpty ? null : refreshToken;
    if (_accessToken != null) {
      await armazenamento.gravar(chaveAccess, _accessToken!);
    } else {
      await armazenamento.remover(chaveAccess);
    }
    if (_refreshToken != null) {
      await armazenamento.gravar(chaveRefresh, _refreshToken!);
    } else {
      await armazenamento.remover(chaveRefresh);
    }
  }

  /// Remove os tokens da memória e do armazenamento.
  Future<void> limparTokens() => definirTokens(null, null);

  Uri _uri(String caminho) {
    final limpo = caminho.startsWith('/') ? caminho : '/$caminho';
    return Uri.parse('$_baseUrl$limpo');
  }

  Map<String, String> _cabecalhos({bool comCorpo = false}) => {
        'Accept': 'application/json',
        if (comCorpo) 'Content-Type': 'application/json; charset=utf-8',
        if ((_accessToken ?? '').isNotEmpty) 'Authorization': 'Bearer $_accessToken',
      };

  Future<dynamic> get(String caminho) => _enviar('GET', caminho);

  Future<dynamic> post(String caminho, [Object? corpo]) => _enviar('POST', caminho, corpo: corpo);

  Future<dynamic> put(String caminho, [Object? corpo]) => _enviar('PUT', caminho, corpo: corpo);

  Future<dynamic> delete(String caminho, [Object? corpo]) => _enviar('DELETE', caminho, corpo: corpo);

  Future<dynamic> _enviar(
    String metodo,
    String caminho, {
    Object? corpo,
    bool tentarRenovar = true,
  }) async {
    final uri = _uri(caminho);
    final http.Response resposta;
    try {
      switch (metodo) {
        case 'GET':
          resposta = await _http.get(uri, headers: _cabecalhos());
        case 'POST':
          resposta = await _http.post(
            uri,
            headers: _cabecalhos(comCorpo: corpo != null),
            body: corpo == null ? null : jsonEncode(corpo),
          );
        case 'PUT':
          resposta = await _http.put(
            uri,
            headers: _cabecalhos(comCorpo: corpo != null),
            body: corpo == null ? null : jsonEncode(corpo),
          );
        case 'DELETE':
          resposta = await _http.delete(
            uri,
            headers: _cabecalhos(comCorpo: corpo != null),
            body: corpo == null ? null : jsonEncode(corpo),
          );
        default:
          throw UnsupportedError('Método HTTP não suportado: $metodo');
      }
    } catch (_) {
      throw const ApiException(0, 'rede', 'Não foi possível conectar ao servidor. Verifique a conexão e tente novamente.');
    }

    final rotaAutenticada = !caminho.startsWith('/v1/auth/');
    if (resposta.statusCode == 401 && tentarRenovar && rotaAutenticada && await _renovarTokens()) {
      return _enviar(metodo, caminho, corpo: corpo, tentarRenovar: false);
    }
    return _interpretar(resposta, rotaAutenticada: rotaAutenticada);
  }

  /// Envia um arquivo por multipart/form-data (campo `arquivo`) via PUT.
  Future<dynamic> putArquivo(String caminho, String nomeArquivo, List<int> bytes) async {
    final requisicao = http.MultipartRequest('PUT', _uri(caminho));
    requisicao.headers['Accept'] = 'application/json';
    if ((_accessToken ?? '').isNotEmpty) {
      requisicao.headers['Authorization'] = 'Bearer $_accessToken';
    }
    requisicao.files.add(http.MultipartFile.fromBytes('arquivo', bytes, filename: nomeArquivo));
    final http.Response resposta;
    try {
      final fluxo = await _http.send(requisicao);
      resposta = await http.Response.fromStream(fluxo);
    } catch (_) {
      throw const ApiException(0, 'rede', 'Não foi possível enviar o arquivo. Verifique a conexão e tente novamente.');
    }
    if (resposta.statusCode == 401 && await _renovarTokens()) {
      return putArquivo(caminho, nomeArquivo, bytes);
    }
    return _interpretar(resposta, rotaAutenticada: true);
  }

  Future<bool> _renovarTokens() async {
    final refresh = _refreshToken;
    if (refresh == null || refresh.isEmpty) return false;
    final emAndamento = _renovacaoEmAndamento;
    if (emAndamento != null) return emAndamento;
    final futuro = _fazerRenovacao(refresh);
    _renovacaoEmAndamento = futuro;
    try {
      return await futuro;
    } finally {
      _renovacaoEmAndamento = null;
    }
  }

  Future<bool> _fazerRenovacao(String refreshToken) async {
    try {
      final resposta = await _http.post(
        _uri('/v1/auth/refresh'),
        headers: {'Accept': 'application/json', 'Content-Type': 'application/json; charset=utf-8'},
        body: jsonEncode({'refresh_token': refreshToken}),
      );
      if (resposta.statusCode < 200 || resposta.statusCode >= 300) return false;
      final dados = jsonDecode(utf8.decode(resposta.bodyBytes));
      if (dados is! Map) return false;
      final access = dados['access_token']?.toString() ?? '';
      final refresh = dados['refresh_token']?.toString() ?? '';
      if (access.isEmpty) return false;
      await definirTokens(access, refresh.isEmpty ? refreshToken : refresh);
      return true;
    } catch (_) {
      return false;
    }
  }

  dynamic _interpretar(http.Response resposta, {required bool rotaAutenticada}) {
    dynamic dados;
    if (resposta.bodyBytes.isNotEmpty) {
      try {
        dados = jsonDecode(utf8.decode(resposta.bodyBytes));
      } catch (_) {
        dados = null;
      }
    }
    if (resposta.statusCode >= 200 && resposta.statusCode < 300) {
      return dados;
    }

    var codigo = 'erro';
    var mensagem = '';
    var campos = <String, String>{};
    final mapa = dados is Map ? dados : null;
    final erro = mapa == null ? null : mapa['erro'];
    if (erro is Map) {
      codigo = erro['codigo']?.toString() ?? 'erro';
      mensagem = erro['mensagem']?.toString() ?? '';
      final camposJson = erro['campos'];
      if (camposJson is Map) {
        camposJson.forEach((chave, valor) {
          campos[chave.toString()] = valor.toString();
        });
      }
    }

    if (resposta.statusCode == 401 && rotaAutenticada) {
      _accessToken = null;
      _refreshToken = null;
      armazenamento.remover(chaveAccess);
      armazenamento.remover(chaveRefresh);
      aoExpirarSessao?.call();
    }

    throw ApiException(
      resposta.statusCode,
      codigo,
      mensagem.isEmpty ? 'Não foi possível concluir a operação (HTTP ${resposta.statusCode}).' : mensagem,
      campos,
    );
  }
}
