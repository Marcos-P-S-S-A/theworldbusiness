/// Erro retornado pela API do TheWorldBusiness.
///
/// O backend responde `{"erro": {"codigo": "...", "mensagem": "...", "campos": {...}}}`;
/// `status == 0` e `codigo == 'rede'` indicam falha de conexão.
class ApiException implements Exception {
  const ApiException(this.status, this.codigo, this.mensagem, [this.campos = const {}]);

  final int status;
  final String codigo;
  final String mensagem;
  final Map<String, String> campos;

  /// Mensagem pronta para exibir ao usuário.
  String get mensagemAmigavel {
    if (mensagem.trim().isNotEmpty) return mensagem;
    if (status == 0) return 'Não foi possível conectar ao servidor. Verifique a conexão.';
    return 'Não foi possível concluir a operação (HTTP $status).';
  }

  /// Erro de validação de um campo específico (`validacao` 422), se houver.
  String? campo(String nome) => campos[nome];

  @override
  String toString() => 'ApiException($status, $codigo): $mensagem';
}

/// Converte qualquer erro capturado em uma mensagem amigável.
String mensagemDeErro(Object erro) {
  if (erro is ApiException) return erro.mensagemAmigavel;
  return 'Algo deu errado. Tente novamente.';
}
