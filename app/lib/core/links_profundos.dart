import 'package:app_links/app_links.dart';

/// Extrai a chave do widget (64 caracteres hexadecimais) de um código, link ou
/// trecho de script de incorporação colado pelo cliente.
String? extrairChaveWidget(String texto) {
  final encontrado = RegExp(r'[0-9a-fA-F]{64}').firstMatch(texto);
  return encontrado?.group(0)?.toLowerCase();
}

/// Fonte de deep links do sistema (app_links em produção; stream controlado nos testes).
abstract class FonteLinks {
  /// Link que abriu o app (null quando o app foi aberto normalmente).
  Future<Uri?> linkInicial();

  /// Links recebidos com o app já aberto.
  Stream<Uri> get links;
}

/// Implementação real usando o pacote app_links (Android, iOS, web).
class FonteLinksAppLinks implements FonteLinks {
  FonteLinksAppLinks([AppLinks? appLinks]) : _appLinks = appLinks ?? AppLinks();

  final AppLinks _appLinks;

  @override
  Future<Uri?> linkInicial() => _appLinks.getInitialLink();

  @override
  Stream<Uri> get links => _appLinks.uriLinkStream;
}

const Set<String> _hostsApp = {
  'app.theworldbusiness.com.br',
  'www.theworldbusiness.com.br',
  'theworldbusiness.com.br',
};

/// Traduz um deep link (esquema próprio `theworldbusiness://` ou URL https do app)
/// para a rota do go_router. Devolve null quando o link não é reconhecido.
///
/// Exemplos:
/// - `theworldbusiness://cliente/<chave>` ou `theworldbusiness:///convite/<chave>`
/// - `https://app.theworldbusiness.com.br/cliente/<chave>` (ou `/convite/<chave>`)
/// - `theworldbusiness://painel`, `theworldbusiness://agentes/<id>/wizard`
String? rotaDeLink(Uri uri) {
  final esquema = uri.scheme.toLowerCase();
  final List<String> segmentos;
  if (esquema == 'theworldbusiness') {
    segmentos = [
      if (uri.host.isNotEmpty) uri.host,
      ...uri.pathSegments.where((s) => s.isNotEmpty),
    ];
  } else if (esquema == 'http' || esquema == 'https') {
    final host = uri.host.toLowerCase();
    final local = host == 'localhost' || host == '127.0.0.1';
    if (!_hostsApp.contains(host) && !local) return null;
    segmentos = uri.pathSegments.where((s) => s.isNotEmpty).toList();
  } else {
    return null;
  }
  if (segmentos.isEmpty) return null;
  switch (segmentos.first) {
    case 'cliente':
    case 'convite':
      if (segmentos.length >= 2) {
        final chave = extrairChaveWidget(segmentos[1]);
        if (chave != null) return '/cliente/$chave';
      }
      return '/cliente';
    case 'agentes':
      if (segmentos.length >= 3 && segmentos[2] == 'wizard' && segmentos[1].isNotEmpty) {
        return '/agentes/${segmentos[1]}/wizard';
      }
      return '/painel';
    case 'painel':
      return '/painel';
    case 'empresa':
      return '/empresa';
    case 'login':
      return '/login';
    case 'registro':
      return '/registro';
  }
  return null;
}

/// Converte a rota recebida em um push (ex.: `/cliente/<chave>` ou `/painel`) ou em
/// um deep link completo para a rota do go_router.
String? rotaParaNavegacao(String? rota) {
  final texto = (rota ?? '').trim();
  if (texto.isEmpty) return null;
  if (texto.startsWith('/')) return texto;
  final uri = Uri.tryParse(texto);
  if (uri == null) return null;
  return rotaDeLink(uri);
}
