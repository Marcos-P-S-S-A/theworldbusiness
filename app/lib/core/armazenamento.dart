import 'package:shared_preferences/shared_preferences.dart';

/// Armazenamento simples de pares chave/valor (tokens de sessão).
abstract class Armazenamento {
  Future<String?> ler(String chave);
  Future<void> gravar(String chave, String valor);
  Future<void> remover(String chave);
}

/// Implementação em memória (usada nos testes).
class ArmazenamentoMemoria implements Armazenamento {
  ArmazenamentoMemoria([Map<String, String>? inicial]) : _valores = {...?inicial};

  final Map<String, String> _valores;

  @override
  Future<String?> ler(String chave) async => _valores[chave];

  @override
  Future<void> gravar(String chave, String valor) async {
    _valores[chave] = valor;
  }

  @override
  Future<void> remover(String chave) async {
    _valores.remove(chave);
  }
}

/// Implementação com SharedPreferences (produção).
class ArmazenamentoPreferencias implements Armazenamento {
  ArmazenamentoPreferencias(this._preferencias);

  final SharedPreferences _preferencias;

  static Future<ArmazenamentoPreferencias> abrir() async {
    return ArmazenamentoPreferencias(await SharedPreferences.getInstance());
  }

  @override
  Future<String?> ler(String chave) async => _preferencias.getString(chave);

  @override
  Future<void> gravar(String chave, String valor) async {
    await _preferencias.setString(chave, valor);
  }

  @override
  Future<void> remover(String chave) async {
    await _preferencias.remove(chave);
  }
}
