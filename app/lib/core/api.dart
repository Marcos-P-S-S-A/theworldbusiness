import 'api_cliente.dart';
import 'erros.dart';
import 'modelos.dart';

/// Repositório da API do TheWorldBusiness (endpoints `/v1`).
class Api {
  Api(this._cliente);

  final ApiCliente _cliente;

  /// Usuário da sessão atual (null quando deslogado).
  Usuario? usuarioAtual;

  set aoExpirarSessao(void Function()? funcao) => _cliente.aoExpirarSessao = funcao;

  // -------------------------------------------------------------------------
  // Autenticação
  // -------------------------------------------------------------------------

  /// Tenta restaurar a sessão a partir dos tokens persistidos (GET /v1/me).
  Future<Usuario?> restaurarSessao() async {
    final token = await _cliente.carregarTokens();
    if (token == null || token.isEmpty) return null;
    try {
      final dados = await _cliente.get('/v1/me');
      usuarioAtual = Usuario.deJson(dados);
      return usuarioAtual;
    } on ApiException catch (erro) {
      if (erro.status == 401) {
        await _cliente.limparTokens();
        usuarioAtual = null;
        return null;
      }
      rethrow;
    }
  }

  Future<Usuario> registrar(String nome, String email, String senha) async {
    final dados = await _cliente.post('/v1/auth/registro', {'nome': nome, 'email': email, 'senha': senha});
    return _aplicarSessao(Sessao.deJson(dados));
  }

  Future<Usuario> entrar(String email, String senha) async {
    final dados = await _cliente.post('/v1/auth/login', {'email': email, 'senha': senha});
    return _aplicarSessao(Sessao.deJson(dados));
  }

  Future<Usuario> _aplicarSessao(Sessao sessao) async {
    await _cliente.definirTokens(sessao.accessToken, sessao.refreshToken);
    usuarioAtual = sessao.usuario;
    return sessao.usuario;
  }

  Future<void> sair() async {
    try {
      await _cliente.post('/v1/auth/logout', {'refresh_token': _cliente.refreshToken ?? ''});
    } catch (_) {
      // Melhor esforço: a sessão local é encerrada mesmo se o servidor não responder.
    }
    await _cliente.limparTokens();
    usuarioAtual = null;
  }

  /// Exclui definitivamente a conta do usuário logado (exige a senha atual).
  /// O servidor cancela assinaturas recorrentes e apaga todos os dados; a sessão local é encerrada.
  Future<void> excluirConta(String senha) async {
    await _cliente.delete('/v1/me', {'senha': senha});
    await _cliente.limparTokens();
    usuarioAtual = null;
  }

  // -------------------------------------------------------------------------
  // Empresa
  // -------------------------------------------------------------------------

  /// Empresa do usuário; null quando ainda não cadastrada (404 empresa_nao_encontrada).
  Future<Empresa?> obterEmpresa() async {
    try {
      final dados = await _cliente.get('/v1/empresa');
      return Empresa.deJson(dados);
    } on ApiException catch (erro) {
      if (erro.status == 404) return null;
      rethrow;
    }
  }

  Future<Empresa> salvarEmpresa(EntradaEmpresa entrada) async {
    final dados = await _cliente.put('/v1/empresa', entrada.paraJson());
    return Empresa.deJson(dados);
  }

  // -------------------------------------------------------------------------
  // Agentes
  // -------------------------------------------------------------------------

  Future<List<Agente>> listarAgentes() async {
    final dados = mapaJson(await _cliente.get('/v1/agentes'));
    return listaJson(dados['agentes']).map(Agente.deJson).toList();
  }

  Future<Agente> obterAgente(String id) async {
    return Agente.deJson(await _cliente.get('/v1/agentes/$id'));
  }

  Future<Agente> criarAgente(EntradaAgente entrada) async {
    return Agente.deJson(await _cliente.post('/v1/agentes', entrada.paraJson()));
  }

  Future<Agente> atualizarAgente(String id, EntradaAgente entrada) async {
    return Agente.deJson(await _cliente.put('/v1/agentes/$id', entrada.paraJson()));
  }

  Future<void> excluirAgente(String id) async {
    await _cliente.delete('/v1/agentes/$id');
  }

  Future<Agente> publicarAgente(String id) async {
    return Agente.deJson(await _cliente.post('/v1/agentes/$id/publicar'));
  }

  Future<Agente> despublicarAgente(String id) async {
    return Agente.deJson(await _cliente.post('/v1/agentes/$id/despublicar'));
  }

  /// Chat de teste do agente; mensagem vazia devolve a saudação inicial.
  Future<String> testarAgente(String id, String mensagem) async {
    final dados = mapaJson(await _cliente.post('/v1/agentes/$id/teste', {'mensagem': mensagem}));
    return textoJson(dados['resposta']);
  }

  Future<void> enviarManualPdf(String agenteId, String nomeArquivo, List<int> bytes) async {
    await _cliente.putArquivo('/v1/agentes/$agenteId/manual', nomeArquivo, bytes);
  }

  Future<void> removerManualPdf(String agenteId) async {
    await _cliente.delete('/v1/agentes/$agenteId/manual');
  }

  // -------------------------------------------------------------------------
  // Catálogo
  // -------------------------------------------------------------------------

  Future<List<ItemCatalogo>> listarCatalogo(String agenteId) async {
    final dados = mapaJson(await _cliente.get('/v1/agentes/$agenteId/catalogo'));
    return listaJson(dados['itens']).map(ItemCatalogo.deJson).toList();
  }

  Future<ItemCatalogo> criarItem(String agenteId, EntradaItem entrada) async {
    return ItemCatalogo.deJson(await _cliente.post('/v1/agentes/$agenteId/catalogo', entrada.paraJson()));
  }

  Future<ItemCatalogo> atualizarItem(String itemId, EntradaItem entrada) async {
    return ItemCatalogo.deJson(await _cliente.put('/v1/catalogo/$itemId', entrada.paraJson()));
  }

  Future<void> excluirItem(String itemId) async {
    await _cliente.delete('/v1/catalogo/$itemId');
  }

  // -------------------------------------------------------------------------
  // Assinatura e pagamentos
  // -------------------------------------------------------------------------

  Future<List<Plano>> listarPlanos() async {
    final dados = mapaJson(await _cliente.get('/v1/planos'));
    return listaJson(dados['planos']).map(Plano.deJson).toList();
  }

  /// Assinatura mais recente do agente; null quando o agente ainda não tem assinatura.
  Future<Assinatura?> consultarAssinatura(String agenteId) async {
    try {
      final dados = await _cliente.get('/v1/agentes/$agenteId/assinatura');
      return Assinatura.deJson(dados);
    } on ApiException catch (erro) {
      if (erro.status == 404) return null;
      rethrow;
    }
  }

  /// Contrata assinatura PIX ou faz upgrade do plano (o app usa PIX; o cartão
  /// recorrente depende do payment_token gerado pela biblioteca da Efí no site).
  Future<ResultadoIniciar> iniciarAssinatura(String agenteId, String plano) async {
    final dados = await _cliente.post('/v1/agentes/$agenteId/assinatura', {
      'plano': plano,
      'forma_pagamento': 'pix',
    });
    return ResultadoIniciar.deJson(dados);
  }

  Future<Assinatura> cancelarAssinatura(String assinaturaId) async {
    return Assinatura.deJson(await _cliente.post('/v1/assinaturas/$assinaturaId/cancelar'));
  }

  // -------------------------------------------------------------------------
  // Canais
  // -------------------------------------------------------------------------

  Future<List<Canal>> listarCanais(String agenteId) async {
    final dados = mapaJson(await _cliente.get('/v1/agentes/$agenteId/canais'));
    return listaJson(dados['canais']).map(Canal.deJson).toList();
  }

  /// Inicia o OAuth da Meta e devolve a URL do login oficial.
  Future<String> iniciarMeta(String agenteId) async {
    final dados = mapaJson(await _cliente.post('/v1/agentes/$agenteId/canais/meta'));
    return textoJson(dados['url']);
  }

  Future<void> excluirCanal(String canalId) async {
    await _cliente.delete('/v1/canais/$canalId');
  }

  // -------------------------------------------------------------------------
  // Experiência do cliente (API pública do widget)
  // -------------------------------------------------------------------------

  /// Vitrine pública do agente dono da chave do widget.
  Future<Vitrine> abrirVitrine(String chave) async {
    final dados = await _cliente.get('/v1/widget/${Uri.encodeComponent(chave)}');
    return Vitrine.deJson(dados);
  }

  /// Horários livres para o item na data (AAAA-MM-DD).
  Future<Disponibilidade> horariosWidget(String chave, String itemId, String data) async {
    final consulta = Uri(queryParameters: {'item_id': itemId, 'data': data}).query;
    final dados = await _cliente.get('/v1/widget/${Uri.encodeComponent(chave)}/horarios?$consulta');
    return Disponibilidade.deJson(dados);
  }

  /// Marca um horário para o cliente.
  Future<AgendamentoCliente> agendarWidget(
    String chave, {
    required String itemId,
    required String data,
    required String horaInicio,
    required String clienteNome,
    required String clienteContato,
    String observacao = '',
  }) async {
    final dados = await _cliente.post('/v1/widget/${Uri.encodeComponent(chave)}/agendamentos', {
      'item_id': itemId,
      'data': data,
      'hora_inicio': horaInicio,
      'cliente_nome': clienteNome,
      'cliente_contato': clienteContato,
      'observacao': observacao,
    });
    return AgendamentoCliente.deJson(dados);
  }

  /// Envia uma mensagem do visitante para o agente do widget e devolve a resposta.
  Future<String> conversarWidget(String chave, String contato, String mensagem) async {
    final dados = mapaJson(await _cliente.post('/v1/widget/${Uri.encodeComponent(chave)}/mensagens', {
      'mensagem': mensagem,
      'contato': contato,
    }));
    return textoJson(dados['resposta']);
  }

  // -------------------------------------------------------------------------
  // Notificações push (token do aparelho/navegador do usuário logado)
  // -------------------------------------------------------------------------

  /// Registra (ou atualiza) o token de push do aparelho para o usuário atual.
  Future<void> registrarDispositivo(String token, String plataforma) async {
    await _cliente.post('/v1/dispositivos', {'token': token, 'plataforma': plataforma});
  }

  /// Remove o token de push do aparelho (ex.: logout).
  Future<void> removerDispositivo(String token) async {
    await _cliente.delete('/v1/dispositivos', {'token': token});
  }
}
