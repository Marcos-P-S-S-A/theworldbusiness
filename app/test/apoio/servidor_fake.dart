import 'dart:convert';

import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:theworldbusiness/core/armazenamento.dart';

/// Backend falso em memória que responde como a API Go do TheWorldBusiness.
/// Usado nos testes de widget/API para exercitar o app de ponta a ponta.
class ServidorFake {
  final Map<String, Map<String, dynamic>> usuarios = {};
  final Map<String, Map<String, dynamic>> empresas = {};
  final Map<String, Map<String, dynamic>> agentes = {};
  final Map<String, Map<String, dynamic>> itens = {};
  final Map<String, Map<String, dynamic>> assinaturas = {};
  final Map<String, List<Map<String, dynamic>>> pagamentos = {};
  final Map<String, Map<String, dynamic>> canais = {};
  final List<Map<String, dynamic>> agendamentos = [];
  final List<Map<String, dynamic>> dispositivos = [];
  final List<String> chamadas = [];

  String? accessToken;
  String? refreshToken;
  String? usuarioAtualId;

  /// Quando true, o access token atual é tratado como expirado (força o refresh).
  bool expirarAccess = false;

  int _seq = 0;
  int _proximo() => ++_seq;

  MockClient get cliente => MockClient(tratar);

  static String _iso(DateTime data) => data.toUtc().toIso8601String();

  http.Response _json(int status, Object? corpo) {
    return http.Response.bytes(
      utf8.encode(jsonEncode(corpo ?? <String, dynamic>{})),
      status,
      headers: {'content-type': 'application/json; charset=utf-8'},
    );
  }

  http.Response _erro(int status, String codigo, String mensagem, [Map<String, String>? campos]) {
    return _json(status, {
      'erro': {
        'codigo': codigo,
        'mensagem': mensagem,
        if (campos != null && campos.isNotEmpty) 'campos': campos,
      },
    });
  }

  http.Response _semConteudo() => http.Response('', 204);

  // -------------------------------------------------------------------------
  // Preparação de cenários
  // -------------------------------------------------------------------------

  Map<String, dynamic> _criarUsuario(String nome, String email, [String senha = 'senha-forte-1']) {
    final usuario = <String, dynamic>{
      'id': 'u-${_proximo()}',
      'nome': nome,
      'email': email.toLowerCase(),
      'senha': senha,
      'papel': 'empresario',
    };
    usuarios[usuario['email'] as String] = usuario;
    return usuario;
  }

  Map<String, dynamic> _usuarioPublico(Map<String, dynamic> u) => {
        'id': u['id'],
        'nome': u['nome'],
        'email': u['email'],
        'papel': u['papel'],
      };

  /// Apaga o usuário e tudo o que pertence a ele (como a exclusão em cascata do banco).
  void _excluirDadosDoUsuario(String usuarioId) {
    final empresa = empresas.remove(usuarioId);
    if (empresa != null) {
      final idsAgentes = agentes.values
          .where((a) => a['empresa_id'] == empresa['id'])
          .map((a) => a['id'] as String)
          .toList();
      for (final agenteId in idsAgentes) {
        agentes.remove(agenteId);
        itens.removeWhere((_, item) => item['agente_id'] == agenteId);
        canais.removeWhere((_, canal) => canal['agente_id'] == agenteId);
        final idsAssinaturas = assinaturas.values
            .where((a) => a['agente_id'] == agenteId)
            .map((a) => a['id'] as String)
            .toList();
        for (final id in idsAssinaturas) {
          assinaturas.remove(id);
          pagamentos.remove(id);
        }
        agendamentos.removeWhere((a) => a['agente_id'] == agenteId);
      }
    }
    dispositivos.removeWhere((d) => d['usuario_id'] == usuarioId);
    usuarios.removeWhere((_, u) => u['id'] == usuarioId);
  }

  Map<String, dynamic> _sessao(Map<String, dynamic> u) {
    final n = _proximo();
    accessToken = 'access-$n';
    refreshToken = 'refresh-$n';
    usuarioAtualId = u['id'] as String;
    return {
      'usuario': _usuarioPublico(u),
      'access_token': accessToken,
      'refresh_token': refreshToken,
      'expira_em': _iso(DateTime.now().add(const Duration(minutes: 15))),
    };
  }

  Map<String, dynamic> criarEmpresa(String usuarioId, {String nome = 'Barbearia da Ana', String estado = 'SP', List<String> municipios = const ['São Paulo']}) {
    final empresa = <String, dynamic>{
      'id': 'e-${_proximo()}',
      'usuario_id': usuarioId,
      'nome': nome,
      'segmento_cnae': '9602-5/01',
      'estado': estado,
      'municipios': municipios,
    };
    empresas[usuarioId] = empresa;
    return empresa;
  }

  String _novaChaveWidget() {
    final sufixo = _seq.toRadixString(16).padLeft(8, '0');
    return 'a1b2c3d4e5f6$sufixo${'0' * 44}';
  }

  Map<String, dynamic> criarAgente(String usuarioId, {String nome = 'Bia', String apresentacao = 'Atendimento da Barbearia da Ana'}) {
    final empresa = empresas[usuarioId]!;
    final agente = <String, dynamic>{
      'id': 'ag-${_proximo()}',
      'empresa_id': empresa['id'],
      'nome': nome,
      'apresentacao': apresentacao,
      'regras': _regrasIniciais(),
      'nome_responsavel': 'Ana Souza',
      'whatsapp_responsavel': '(11) 99999-0000',
      'whatsapp_transferencia': '+55 (11) 98888-7777',
      'manual_pdf_nome': '',
      'status': 'rascunho',
      'criado_em': _iso(DateTime.now()),
      'atualizado_em': _iso(DateTime.now()),
    };
    agentes[agente['id'] as String] = agente;
    final canalId = 'c-${_proximo()}';
    canais[canalId] = {
      'id': canalId,
      'agente_id': agente['id'],
      'tipo': 'widget',
      'status': 'conectado',
      'identificador_externo': _novaChaveWidget(),
    };
    return agente;
  }

  Map<String, dynamic> _regrasIniciais() => {
        'realiza_agendamentos': true,
        'modalidades': ['local_atendimento'],
        'gerencia_agenda': true,
        'dias_funcionamento': [0, 1, 2, 3, 4],
        'horarios_por_dia': {
          for (final dia in [0, 1, 2, 3, 4])
            '$dia': {'abertura': '09:00', 'fechamento': '18:00', 'intervalo_inicio': '12:00', 'intervalo_fim': '13:00'},
        },
        'vende_produtos': false,
        'tipos_produto': <String>[],
        'regras_limite': '',
      };

  /// Cria usuário + empresa e grava os tokens no armazenamento (sessão pronta).
  Future<Map<String, dynamic>> prepararSessaoComEmpresa(ArmazenamentoMemoria armazenamento, {String nome = 'Ana', String email = 'ana@exemplo.com', bool comAgente = false}) async {
    final usuario = _criarUsuario(nome, email);
    criarEmpresa(usuario['id'] as String);
    if (comAgente) {
      criarAgente(usuario['id'] as String);
    }
    final sessao = _sessao(usuario);
    await armazenamento.gravar('access_token', sessao['access_token'] as String);
    await armazenamento.gravar('refresh_token', sessao['refresh_token'] as String);
    return usuario;
  }

  // -------------------------------------------------------------------------
  // Helpers de autenticação e visões públicas
  // -------------------------------------------------------------------------

  Map<String, dynamic>? _usuarioDaRequisicao(http.Request req) {
    final cabecalho = req.headers['authorization'] ?? req.headers['Authorization'] ?? '';
    if (!cabecalho.startsWith('Bearer ')) return null;
    final token = cabecalho.substring(7);
    if (expirarAccess || accessToken == null || token != accessToken) return null;
    final id = usuarioAtualId;
    if (id == null) return null;
    return usuarios.values.where((u) => u['id'] == id).firstOrNull;
  }

  Map<String, dynamic>? _agenteDoUsuario(http.Request req, String agenteId) {
    final usuario = _usuarioDaRequisicao(req);
    if (usuario == null) return null;
    final empresa = empresas[usuario['id']];
    final agente = agentes[agenteId];
    if (empresa == null || agente == null || agente['empresa_id'] != empresa['id']) return null;
    return agente;
  }

  Map<String, dynamic>? _itemDoUsuario(http.Request req, String itemId) {
    final item = itens[itemId];
    if (item == null) return null;
    if (_agenteDoUsuario(req, item['agente_id'] as String) == null) return null;
    return item;
  }

  Map<String, dynamic> _pagamentoPublico(Map<String, dynamic> p) => {
        'id': p['id'],
        'assinatura_id': p['assinatura_id'],
        'gateway_id': p['gateway_id'],
        'tipo': p['tipo'],
        'valor_centavos': p['valor_centavos'],
        'status': p['status'],
        if (p['pago_em'] != null) 'pago_em': p['pago_em'],
        'payload': p['payload'] ?? <String, dynamic>{},
      };

  Map<String, dynamic> _assinaturaPublica(Map<String, dynamic> a) {
    final pags = pagamentos[a['id']] ?? const <Map<String, dynamic>>[];
    final pendentes = pags.where((p) => p['status'] == 'pendente').toList();
    return {
      'id': a['id'],
      'agente_id': a['agente_id'],
      'plano': a['plano'],
      'status': a['status'],
      if (a['inicio_em'] != null) 'inicio_em': a['inicio_em'],
      if (a['fim_em'] != null) 'fim_em': a['fim_em'],
      if (pendentes.isNotEmpty) 'pagamento_pendente': _pagamentoPublico(pendentes.last),
    };
  }

  bool _temAssinaturaAtiva(String agenteId) {
    final agora = DateTime.now();
    return assinaturas.values.any((a) {
      if (a['agente_id'] != agenteId || a['status'] != 'ativa') return false;
      final fim = DateTime.tryParse(a['fim_em'] as String? ?? '');
      return fim == null || fim.isAfter(agora);
    });
  }

  /// Confirma o pagamento PIX pendente da assinatura (simula o webhook da Efí).
  void confirmarPagamentoPendente(String assinaturaId) {
    final assinatura = assinaturas[assinaturaId];
    if (assinatura == null) return;
    final pags = pagamentos[assinaturaId] ?? <Map<String, dynamic>>[];
    final pendentes = pags.where((p) => p['status'] == 'pendente').toList();
    if (pendentes.isEmpty) return;
    final pag = pendentes.last;
    final agora = DateTime.now();
    pag['status'] = 'pago';
    pag['pago_em'] = _iso(agora);
    final payload = (pag['payload'] as Map).cast<String, dynamic>();
    final planoCodigo = (payload['plano'] ?? assinatura['plano']) as String;
    final meses = planoCodigo == 'anual' ? 12 : 1;
    assinatura['plano'] = planoCodigo;
    assinatura['status'] = 'ativa';
    if (pag['tipo'] == 'upgrade' || assinatura['inicio_em'] == null) {
      assinatura['inicio_em'] = _iso(agora);
      assinatura['fim_em'] = _iso(agora.add(Duration(days: 30 * meses)));
    } else {
      final fimAtual = DateTime.tryParse(assinatura['fim_em'] as String? ?? '');
      final base = (fimAtual != null && fimAtual.isAfter(agora)) ? fimAtual : agora;
      assinatura['fim_em'] = _iso(base.add(Duration(days: 30 * meses)));
    }
    final agente = agentes[assinatura['agente_id']];
    if (agente != null && agente['status'] == 'suspenso') agente['status'] = 'publicado';
  }

  // -------------------------------------------------------------------------
  // Roteamento
  // -------------------------------------------------------------------------

  Future<http.Response> tratar(http.Request req) async {
    final metodo = req.method;
    final caminho = req.url.path;
    chamadas.add('$metodo $caminho');
    final seg = req.url.pathSegments;

    dynamic corpo;
    if (req.body.isNotEmpty) {
      try {
        corpo = jsonDecode(req.body);
      } catch (_) {
        corpo = null;
      }
    }
    final dados = corpo is Map ? corpo.cast<String, dynamic>() : <String, dynamic>{};

    // ---- Área pública do widget (experiência do cliente) ----
    if (seg.length >= 3 && seg[0] == 'v1' && seg[1] == 'widget') {
      final (agente, erroWidget) = _resolverWidget(seg[2]);
      if (erroWidget != null) return erroWidget;
      if (seg.length == 3 && metodo == 'GET') {
        return _json(200, _vitrine(agente!));
      }
      if (seg.length == 4 && seg[3] == 'mensagens' && metodo == 'POST') {
        final mensagem = (dados['mensagem'] ?? '').toString().trim();
        if (mensagem.isEmpty) return _erro(422, 'validacao', 'Dados inválidos.', {'mensagem': 'Informe a mensagem.'});
        return _json(200, {'resposta': 'Resposta de ${agente!['nome']} para: $mensagem', 'conversa_id': 'cv-${_proximo()}'});
      }
      if (seg.length == 4 && seg[3] == 'horarios' && metodo == 'GET') {
        return _horariosWidget(agente!, req.url.queryParameters['item_id'] ?? '', req.url.queryParameters['data'] ?? '');
      }
      if (seg.length == 4 && seg[3] == 'agendamentos' && metodo == 'POST') {
        return _agendarWidget(agente!, dados);
      }
    }

    // ---- Autenticação ----
    if (metodo == 'POST' && caminho == '/v1/auth/registro') {
      final nome = (dados['nome'] ?? '').toString().trim();
      final email = (dados['email'] ?? '').toString().trim().toLowerCase();
      final senha = (dados['senha'] ?? '').toString();
      final campos = <String, String>{};
      if (nome.isEmpty) campos['nome'] = 'Informe seu nome.';
      if (!email.contains('@') || !email.contains('.')) campos['email'] = 'Informe um e-mail válido.';
      if (senha.length < 8) campos['senha'] = 'Use pelo menos 8 caracteres.';
      if (campos.isNotEmpty) return _erro(422, 'validacao', 'Dados inválidos.', campos);
      if (usuarios.containsKey(email)) return _erro(409, 'email_em_uso', 'Já existe uma conta com este e-mail.');
      final usuario = _criarUsuario(nome, email, senha);
      return _json(201, _sessao(usuario));
    }
    if (metodo == 'POST' && caminho == '/v1/auth/login') {
      final email = (dados['email'] ?? '').toString().trim().toLowerCase();
      final senha = (dados['senha'] ?? '').toString();
      final usuario = usuarios[email];
      if (usuario == null || usuario['senha'] != senha) {
        return _erro(401, 'credenciais_invalidas', 'E-mail ou senha inválidos.');
      }
      return _json(200, _sessao(usuario));
    }
    if (metodo == 'POST' && caminho == '/v1/auth/refresh') {
      final token = (dados['refresh_token'] ?? '').toString();
      if (refreshToken == null || token != refreshToken) {
        return _erro(401, 'refresh_invalido', 'Sessão expirada. Entre novamente.');
      }
      final usuario = usuarios.values.where((u) => u['id'] == usuarioAtualId).firstOrNull;
      if (usuario == null) return _erro(401, 'refresh_invalido', 'Sessão expirada. Entre novamente.');
      expirarAccess = false;
      return _json(200, _sessao(usuario));
    }
    if (metodo == 'POST' && caminho == '/v1/auth/logout') {
      accessToken = null;
      refreshToken = null;
      usuarioAtualId = null;
      return _semConteudo();
    }

    if (caminho == '/v1/planos' && metodo == 'GET') {
      return _json(200, {
        'planos': [
          {'codigo': 'mensal', 'preco_centavos': 19990, 'periodicidade_meses': 1},
          {'codigo': 'anual', 'preco_centavos': 179880, 'periodicidade_meses': 12},
        ],
      });
    }

    // ---- Daqui em diante exige autenticação ----
    final usuario = _usuarioDaRequisicao(req);
    if (usuario == null) {
      return _erro(401, 'token_invalido', 'Sessão inválida ou expirada.');
    }

    if (metodo == 'GET' && caminho == '/v1/me') {
      return _json(200, _usuarioPublico(usuario));
    }
    if (metodo == 'DELETE' && caminho == '/v1/me') {
      final senha = (dados['senha'] ?? '').toString();
      if (senha.trim().isEmpty) {
        return _erro(422, 'validacao', 'Dados inválidos.', {'senha': 'Informe sua senha para confirmar a exclusão.'});
      }
      if (usuario['senha'] != senha) {
        return _erro(403, 'senha_invalida', 'Senha incorreta.');
      }
      _excluirDadosDoUsuario(usuario['id'] as String);
      accessToken = null;
      refreshToken = null;
      usuarioAtualId = null;
      return _semConteudo();
    }

    // ---- Dispositivos de push ----
    if (caminho == '/v1/dispositivos' && metodo == 'POST') {
      final token = (dados['token'] ?? '').toString().trim();
      final plataforma = (dados['plataforma'] ?? '').toString().trim();
      final campos = <String, String>{};
      if (token.length < 10) campos['token'] = 'Token do dispositivo inválido.';
      if (!const ['android', 'ios', 'web'].contains(plataforma)) {
        campos['plataforma'] = 'Plataforma inválida (use android, ios ou web).';
      }
      if (campos.isNotEmpty) return _erro(422, 'validacao', 'Dados inválidos.', campos);
      dispositivos.removeWhere((d) => d['token'] == token);
      dispositivos.add({'token': token, 'plataforma': plataforma, 'usuario_id': usuario['id']});
      return _semConteudo();
    }
    if (caminho == '/v1/dispositivos' && metodo == 'DELETE') {
      final token = (dados['token'] ?? '').toString().trim();
      if (token.isEmpty) return _erro(422, 'validacao', 'Dados inválidos.', {'token': 'Informe o token do dispositivo.'});
      dispositivos.removeWhere((d) => d['token'] == token && d['usuario_id'] == usuario['id']);
      return _semConteudo();
    }

    // ---- Empresa ----
    if (metodo == 'GET' && caminho == '/v1/empresa') {
      final empresa = empresas[usuario['id']];
      if (empresa == null) return _erro(404, 'empresa_nao_encontrada', 'Cadastre sua empresa primeiro.');
      return _json(200, empresa);
    }
    if (metodo == 'PUT' && caminho == '/v1/empresa') {
      final nome = (dados['nome'] ?? '').toString().trim();
      final cnae = (dados['segmento_cnae'] ?? '').toString().trim();
      final estado = (dados['estado'] ?? '').toString().trim().toUpperCase();
      final municipios = (dados['municipios'] as List? ?? const []).map((m) => m.toString().trim()).where((m) => m.isNotEmpty).toList();
      final campos = <String, String>{};
      if (nome.isEmpty) campos['nome'] = 'Informe o nome da empresa.';
      if (cnae.isEmpty) campos['segmento_cnae'] = 'Informe o segmento CNAE.';
      if (estado.length != 2) campos['estado'] = 'Selecione a UF.';
      if (campos.isNotEmpty) return _erro(422, 'validacao', 'Dados inválidos.', campos);
      final existente = empresas[usuario['id']];
      final empresa = <String, dynamic>{
        'id': existente?['id'] ?? 'e-${_proximo()}',
        'usuario_id': usuario['id'],
        'nome': nome,
        'segmento_cnae': cnae,
        'estado': estado,
        'municipios': municipios,
      };
      empresas[usuario['id'] as String] = empresa;
      return _json(200, empresa);
    }

    // ---- Agentes ----
    if (metodo == 'GET' && caminho == '/v1/agentes') {
      final empresa = empresas[usuario['id']];
      final lista = agentes.values.where((a) => empresa != null && a['empresa_id'] == empresa['id']).toList();
      return _json(200, {'agentes': lista});
    }
    if (metodo == 'POST' && caminho == '/v1/agentes') {
      final empresa = empresas[usuario['id']];
      if (empresa == null) return _erro(409, 'empresa_nao_cadastrada', 'Cadastre sua empresa primeiro.');
      final validacao = _validarAgente(dados);
      if (validacao != null) return _erro(422, 'validacao', 'Dados inválidos.', validacao);
      final agente = <String, dynamic>{
        'id': 'ag-${_proximo()}',
        'empresa_id': empresa['id'],
        'nome': (dados['nome'] ?? '').toString().trim(),
        'apresentacao': (dados['apresentacao'] ?? '').toString().trim(),
        'regras': _normalizarRegras(dados['regras'] is Map ? (dados['regras'] as Map).cast<String, dynamic>() : <String, dynamic>{}),
        'nome_responsavel': (dados['nome_responsavel'] ?? '').toString().trim(),
        'whatsapp_responsavel': (dados['whatsapp_responsavel'] ?? '').toString().trim(),
        'whatsapp_transferencia': (dados['whatsapp_transferencia'] ?? '').toString().trim(),
        'manual_pdf_nome': '',
        'status': 'rascunho',
        'criado_em': _iso(DateTime.now()),
        'atualizado_em': _iso(DateTime.now()),
      };
      agentes[agente['id'] as String] = agente;
      final canalId = 'c-${_proximo()}';
      canais[canalId] = {
        'id': canalId,
        'agente_id': agente['id'],
        'tipo': 'widget',
        'status': 'conectado',
        'identificador_externo': _novaChaveWidget(),
      };
      return _json(201, agente);
    }

    if (seg.length >= 3 && seg[0] == 'v1' && seg[1] == 'agentes') {
      final agenteId = seg[2];
      final agente = _agenteDoUsuario(req, agenteId);

      if (seg.length == 3 && agente != null) {
        if (metodo == 'GET') return _json(200, agente);
        if (metodo == 'PUT') {
          final validacao = _validarAgente(dados);
          if (validacao != null) return _erro(422, 'validacao', 'Dados inválidos.', validacao);
          agente['nome'] = (dados['nome'] ?? '').toString().trim();
          agente['apresentacao'] = (dados['apresentacao'] ?? '').toString().trim();
          agente['regras'] = _normalizarRegras(dados['regras'] is Map ? (dados['regras'] as Map).cast<String, dynamic>() : <String, dynamic>{});
          agente['nome_responsavel'] = (dados['nome_responsavel'] ?? '').toString().trim();
          agente['whatsapp_responsavel'] = (dados['whatsapp_responsavel'] ?? '').toString().trim();
          agente['whatsapp_transferencia'] = (dados['whatsapp_transferencia'] ?? '').toString().trim();
          agente['atualizado_em'] = _iso(DateTime.now());
          return _json(200, agente);
        }
        if (metodo == 'DELETE') {
          agentes.remove(agenteId);
          itens.removeWhere((_, item) => item['agente_id'] == agenteId);
          canais.removeWhere((_, canal) => canal['agente_id'] == agenteId);
          assinaturas.removeWhere((_, a) => a['agente_id'] == agenteId);
          return _semConteudo();
        }
      }
      if (agente == null) return _erro(404, 'agente_nao_encontrado', 'Agente não encontrado.');

      if (seg.length == 4 && seg[3] == 'publicar' && metodo == 'POST') {
        if (!_temAssinaturaAtiva(agenteId)) {
          return _erro(402, 'assinatura_inativa', 'É necessário ter uma assinatura ativa para publicar o agente.');
        }
        agente['status'] = 'publicado';
        return _json(200, agente);
      }
      if (seg.length == 4 && seg[3] == 'despublicar' && metodo == 'POST') {
        agente['status'] = 'rascunho';
        return _json(200, agente);
      }
      if (seg.length == 4 && seg[3] == 'teste' && metodo == 'POST') {
        final mensagem = (dados['mensagem'] ?? '').toString().trim();
        final listaItens = itens.values.where((i) => i['agente_id'] == agenteId).toList();
        final preco = listaItens.isEmpty ? '' : ' Temos ${listaItens.first['nome']} por R\$ ${((listaItens.first['preco_centavos'] as int) / 100).toStringAsFixed(2).replaceAll('.', ',')}.';
        final resposta = mensagem.isEmpty
            ? 'Olá! Sou ${agente['nome']}. ${agente['apresentacao']}.$preco'
            : 'Resposta de ${agente['nome']} para: $mensagem.$preco';
        return _json(200, {'resposta': resposta});
      }
      if (seg.length == 4 && seg[3] == 'manual') {
        if (metodo == 'PUT') {
          agente['manual_pdf_nome'] = 'manual.pdf';
          return _json(200, {'manual_pdf_nome': 'manual.pdf'});
        }
        if (metodo == 'DELETE') {
          agente['manual_pdf_nome'] = '';
          return _semConteudo();
        }
      }

      // ---- Catálogo ----
      if (seg.length == 4 && seg[3] == 'catalogo') {
        if (metodo == 'GET') {
          final lista = itens.values.where((i) => i['agente_id'] == agenteId).toList();
          return _json(200, {'itens': lista});
        }
        if (metodo == 'POST') {
          final total = itens.values.where((i) => i['agente_id'] == agenteId).length;
          if (total >= 10) return _erro(409, 'limite_catalogo', 'O catálogo permite no máximo 10 itens por agente.');
          final validacao = _validarItem(agente, dados);
          if (validacao != null) return _erro(422, 'validacao', 'Dados inválidos.', validacao);
          final item = _montarItem(agenteId, dados, id: 'it-${_proximo()}');
          itens[item['id'] as String] = item;
          return _json(201, item);
        }
      }

      // ---- Canais ----
      if (seg.length == 4 && seg[3] == 'canais' && metodo == 'GET') {
        final lista = canais.values.where((c) => c['agente_id'] == agenteId).toList();
        return _json(200, {'canais': lista});
      }
      if (seg.length == 5 && seg[3] == 'canais' && seg[4] == 'meta' && metodo == 'POST') {
        return _json(200, {'url': 'https://www.facebook.com/v21.0/dialog/oauth?client_id=fake&state=abc'});
      }

      // ---- Assinatura do agente ----
      if (seg.length == 4 && seg[3] == 'assinatura') {
        if (metodo == 'GET') {
          final lista = assinaturas.values.where((a) => a['agente_id'] == agenteId).toList()
            ..sort((a, b) => (b['criado_em'] as String).compareTo(a['criado_em'] as String));
          if (lista.isEmpty) return _erro(404, 'assinatura_nao_encontrada', 'Este agente ainda não possui assinatura.');
          return _json(200, _assinaturaPublica(lista.first));
        }
        if (metodo == 'POST') {
          final plano = (dados['plano'] ?? '').toString();
          if (plano != 'mensal' && plano != 'anual') {
            return _erro(422, 'validacao', 'Dados inválidos.', {'plano': 'Plano inválido (use mensal ou anual).'});
          }
          final forma = (dados['forma_pagamento'] ?? '').toString();
          if (forma != 'pix' && forma != 'cartao') {
            return _erro(422, 'validacao', 'Dados inválidos.', {'forma_pagamento': 'Forma de pagamento inválida (use pix ou cartao).'});
          }
          final preco = plano == 'anual' ? 179880 : 19990;
          final agora = DateTime.now();
          final existentes = assinaturas.values.where((a) => a['agente_id'] == agenteId).toList()
            ..sort((a, b) => (b['criado_em'] as String).compareTo(a['criado_em'] as String));
          final recente = existentes.isEmpty ? null : existentes.first;
          final ativas = existentes.where((a) {
            if (a['status'] != 'ativa') return false;
            final fim = DateTime.tryParse(a['fim_em'] as String? ?? '');
            return fim == null || fim.isAfter(agora);
          }).toList();
          final ativa = ativas.isEmpty ? null : ativas.first;

          var tipo = 'assinatura';
          var credito = 0;
          late Map<String, dynamic> alvo;
          if (ativa != null) {
            if (ativa['plano'] == plano) {
              return _erro(409, 'assinatura_ja_ativa', 'Já existe uma assinatura ativa deste plano para o agente.');
            }
            if (!(ativa['plano'] == 'mensal' && plano == 'anual')) {
              return _erro(409, 'plano_nao_suportado', 'A troca desse plano não é suportada; cancele a assinatura e contrate o novo plano.');
            }
            tipo = 'upgrade';
            credito = 9000;
            alvo = ativa;
          } else if (recente != null && recente['status'] == 'pendente') {
            alvo = recente;
            alvo['plano'] = plano;
          } else {
            alvo = {
              'id': 'a-${_proximo()}',
              'agente_id': agenteId,
              'plano': plano,
              'status': 'pendente',
              'criado_em': _iso(agora),
            };
            assinaturas[alvo['id'] as String] = alvo;
          }
          // Cobrança pendente válida do mesmo tipo/plano/forma é reaproveitada (idempotente).
          for (final pag in pagamentos[alvo['id']] ?? <Map<String, dynamic>>[]) {
            if (pag['status'] != 'pendente' || pag['tipo'] != tipo) continue;
            final payload = (pag['payload'] as Map).cast<String, dynamic>();
            if (payload['plano'] != plano || payload['forma_pagamento'] != forma) continue;
            final expira = DateTime.tryParse(payload['expira_em'] as String? ?? '');
            if (forma == 'pix' && expira != null && !expira.isAfter(agora)) continue;
            return _json(201, {
              'assinatura': _assinaturaPublica(alvo),
              'pagamento': _pagamentoPublico(pag),
              'pix': {
                'txid': payload['txid'],
                'copia_e_cola': payload['copia_e_cola'],
                'expira_em': payload['expira_em'],
              },
            });
          }
          for (final pag in pagamentos[alvo['id']] ?? <Map<String, dynamic>>[]) {
            if (pag['status'] == 'pendente') pag['status'] = 'falhou';
          }
          final valor = preco - credito;
          final txid = 'tx-${_proximo()}';
          final pagamento = <String, dynamic>{
            'id': 'p-${_proximo()}',
            'assinatura_id': alvo['id'],
            'gateway': 'efipay',
            'gateway_id': txid,
            'tipo': tipo,
            'valor_centavos': valor,
            'status': 'pendente',
            'payload': {
              'forma_pagamento': 'pix',
              'plano': plano,
              'credito_centavos': credito,
              'txid': txid,
              'copia_e_cola': 'PIX-COPIA-$txid',
              'expira_em': _iso(agora.add(const Duration(hours: 1))),
            },
            'criado_em': _iso(agora),
          };
          (pagamentos[alvo['id']] ??= []).add(pagamento);
          return _json(201, {
            'assinatura': _assinaturaPublica(alvo),
            'pagamento': _pagamentoPublico(pagamento),
            'pix': {
              'txid': txid,
              'copia_e_cola': 'PIX-COPIA-$txid',
              'expira_em': pagamento['payload']['expira_em'],
            },
          });
        }
      }
    }

    // ---- Catálogo (item individual) ----
    if (seg.length == 3 && seg[0] == 'v1' && seg[1] == 'catalogo') {
      final item = _itemDoUsuario(req, seg[2]);
      if (item == null) return _erro(404, 'item_nao_encontrado', 'Item não encontrado.');
      if (metodo == 'PUT') {
        final agente = agentes[item['agente_id']];
        final validacao = _validarItem(agente!, dados);
        if (validacao != null) return _erro(422, 'validacao', 'Dados inválidos.', validacao);
        final atualizado = _montarItem(item['agente_id'] as String, dados, id: item['id'] as String);
        itens[item['id'] as String] = atualizado;
        return _json(200, atualizado);
      }
      if (metodo == 'DELETE') {
        itens.remove(seg[2]);
        return _semConteudo();
      }
    }

    // ---- Cancelamento de assinatura ----
    if (metodo == 'POST' && seg.length == 4 && seg[0] == 'v1' && seg[1] == 'assinaturas' && seg[3] == 'cancelar') {
      final assinatura = assinaturas[seg[2]];
      final agente = assinatura == null ? null : agentes[assinatura['agente_id']];
      final empresa = empresas[usuario['id']];
      if (assinatura == null || agente == null || empresa == null || agente['empresa_id'] != empresa['id']) {
        return _erro(404, 'assinatura_nao_encontrada', 'Assinatura não encontrada.');
      }
      if (assinatura['status'] != 'ativa' && assinatura['status'] != 'pendente') {
        return _erro(409, 'assinatura_nao_cancelavel', 'Esta assinatura não pode ser cancelada.');
      }
      for (final pag in pagamentos[assinatura['id']] ?? <Map<String, dynamic>>[]) {
        if (pag['status'] == 'pendente') pag['status'] = 'falhou';
      }
      assinatura['status'] = 'cancelada';
      if (agente['status'] == 'publicado') agente['status'] = 'suspenso';
      return _json(200, _assinaturaPublica(assinatura));
    }

    // ---- Canais (exclusão) ----
    if (seg.length == 3 && seg[0] == 'v1' && seg[1] == 'canais' && metodo == 'DELETE') {
      final canal = canais[seg[2]];
      if (canal == null) return _erro(404, 'canal_nao_encontrado', 'Canal não encontrado.');
      if (canal['tipo'] == 'widget') return _erro(409, 'canal_widget_protegido', 'O canal do widget não pode ser desconectado.');
      canais.remove(seg[2]);
      return _semConteudo();
    }

    return _erro(404, 'rota_nao_encontrada', 'Rota não encontrada.');
  }

  // -------------------------------------------------------------------------
  // Experiência do cliente (widget público): vitrine, horários e agendamento
  // -------------------------------------------------------------------------

  (Map<String, dynamic>?, http.Response?) _resolverWidget(String chave) {
    final canal = canais.values
        .where((c) => c['tipo'] == 'widget' && c['identificador_externo'] == chave && c['status'] == 'conectado')
        .firstOrNull;
    if (canal == null) return (null, _erro(404, 'widget_nao_encontrado', 'Widget não encontrado.'));
    final agente = agentes[canal['agente_id']];
    if (agente == null) return (null, _erro(404, 'widget_nao_encontrado', 'Widget não encontrado.'));
    if (agente['status'] != 'publicado') return (null, _erro(403, 'agente_nao_publicado', 'Este agente ainda não foi publicado.'));
    if (!_temAssinaturaAtiva(agente['id'] as String)) {
      return (null, _erro(402, 'assinatura_inativa', 'É necessário ter uma assinatura ativa para usar este recurso.'));
    }
    return (agente, null);
  }

  String chaveWidgetDoAgente(String agenteId) {
    return canais.values.firstWhere((c) => c['agente_id'] == agenteId && c['tipo'] == 'widget')['identificador_externo'] as String;
  }

  /// Publica o agente com uma assinatura mensal ativa (cenário dos testes do cliente).
  void publicarComAssinatura(String agenteId) {
    final agora = DateTime.now();
    final id = 'a-publicada-$agenteId';
    assinaturas[id] = {
      'id': id,
      'agente_id': agenteId,
      'plano': 'mensal',
      'status': 'ativa',
      'inicio_em': _iso(agora),
      'fim_em': _iso(agora.add(const Duration(days: 30))),
      'criado_em': _iso(agora),
    };
    agentes[agenteId]!['status'] = 'publicado';
  }

  /// Insere um item de catálogo diretamente (cenário dos testes do cliente).
  Map<String, dynamic> criarItemTeste({
    required String agenteId,
    required String nome,
    String tipo = 'servico',
    int precoCentavos = 4500,
    int? duracao,
    String duracaoUnidade = 'minuto',
    String link = '',
    bool ativo = true,
  }) {
    final id = 'it-${_proximo()}';
    final item = <String, dynamic>{
      'id': id,
      'agente_id': agenteId,
      'nome': nome,
      'tipo': tipo,
      'preco_centavos': precoCentavos,
      'duracao': duracao,
      'duracao_unidade': duracao == null ? '' : duracaoUnidade,
      'link': link,
      'ativo': ativo,
      'criado_em': _iso(DateTime.now()),
      'atualizado_em': _iso(DateTime.now()),
    };
    itens[id] = item;
    return item;
  }

  bool _agendamentoHabilitado(Map<String, dynamic> agente) {
    final regras = (agente['regras'] as Map).cast<String, dynamic>();
    final dias = regras['dias_funcionamento'] as List? ?? const [];
    final horarios = regras['horarios_por_dia'] as Map? ?? const {};
    return regras['realiza_agendamentos'] == true &&
        regras['gerencia_agenda'] == true &&
        dias.isNotEmpty &&
        horarios.isNotEmpty;
  }

  Map<String, dynamic> _vitrine(Map<String, dynamic> agente) {
    final regras = (agente['regras'] as Map).cast<String, dynamic>();
    final dias = (regras['dias_funcionamento'] as List? ?? const []).map((d) => (d as num).toInt()).toList();
    final horarios = regras['horarios_por_dia'] is Map ? (regras['horarios_por_dia'] as Map).cast<String, dynamic>() : <String, dynamic>{};
    final habilitado = _agendamentoHabilitado(agente);
    final empresa = empresas.values.where((e) => e['id'] == agente['empresa_id']).firstOrNull;
    final catalogo = itens.values.where((i) => i['agente_id'] == agente['id'] && i['ativo'] != false).map((i) {
      return {
        'id': i['id'],
        'nome': i['nome'],
        'tipo': i['tipo'],
        'preco_centavos': i['preco_centavos'],
        if (i['duracao'] != null) 'duracao': i['duracao'],
        if ((i['duracao_unidade'] ?? '').toString().isNotEmpty) 'duracao_unidade': i['duracao_unidade'],
        if ((i['link'] ?? '').toString().isNotEmpty) 'link': i['link'],
      };
    }).toList();
    return {
      'agente': {'nome': agente['nome'], 'apresentacao': agente['apresentacao']},
      'empresa': {'nome': empresa?['nome'] ?? ''},
      'catalogo': catalogo,
      'agendamento': {
        'habilitado': habilitado,
        'dias_funcionamento': habilitado ? dias : <int>[],
        'horarios_por_dia': habilitado ? horarios : <String, dynamic>{},
      },
    };
  }

  int? _minutosDoHorario(String valor) {
    if (valor.length != 5 || valor[2] != ':') return null;
    final hora = int.tryParse(valor.substring(0, 2));
    final minuto = int.tryParse(valor.substring(3));
    if (hora == null || minuto == null || hora < 0 || hora > 23 || minuto < 0 || minuto > 59) return null;
    return hora * 60 + minuto;
  }

  String _formatarMinutos(int minutos) => '${(minutos ~/ 60).toString().padLeft(2, '0')}:${(minutos % 60).toString().padLeft(2, '0')}';

  int? _duracaoAgendavel(Map<String, dynamic> item) {
    final duracao = item['duracao'];
    if (duracao is! num || duracao <= 0) return null;
    if (item['duracao_unidade'] == 'minuto') return duracao.toInt();
    if (item['duracao_unidade'] == 'hora') return duracao.toInt() * 60;
    return null;
  }

  List<String> _slotsBase(Map<String, dynamic> regras, DateTime diaData, int duracao, DateTime agora) {
    final resultado = <String>[];
    if (duracao <= 0) return resultado;
    final dia = diaData.weekday - 1; // 0 = segunda ... 6 = domingo
    final dias = (regras['dias_funcionamento'] as List? ?? const []).map((d) => (d as num).toInt()).toList();
    if (!dias.contains(dia)) return resultado;
    final horarios = (regras['horarios_por_dia'] as Map? ?? const {}).cast<String, dynamic>();
    final horario = horarios['$dia'];
    if (horario is! Map) return resultado;
    final abertura = _minutosDoHorario((horario['abertura'] ?? '').toString());
    final fechamento = _minutosDoHorario((horario['fechamento'] ?? '').toString());
    if (abertura == null || fechamento == null || abertura >= fechamento) return resultado;
    final iniIntervalo = _minutosDoHorario((horario['intervalo_inicio'] ?? '').toString());
    final fimIntervalo = _minutosDoHorario((horario['intervalo_fim'] ?? '').toString());
    final temIntervalo = iniIntervalo != null && fimIntervalo != null && fimIntervalo > iniIntervalo;
    for (var inicio = abertura; inicio + duracao <= fechamento; inicio += duracao) {
      final fim = inicio + duracao;
      if (temIntervalo && inicio < fimIntervalo && fim > iniIntervalo) continue;
      final slot = DateTime(diaData.year, diaData.month, diaData.day, inicio ~/ 60, inicio % 60);
      if (!slot.isAfter(agora)) continue;
      resultado.add(_formatarMinutos(inicio));
    }
    return resultado;
  }

  List<String> _slotsLivres(Map<String, dynamic> agente, DateTime diaData, String data, int duracao, DateTime agora) {
    final regras = (agente['regras'] as Map).cast<String, dynamic>();
    final base = _slotsBase(regras, diaData, duracao, agora);
    if (base.isEmpty) return base;
    final ocupados = agendamentos.where((a) => a['agente_id'] == agente['id'] && a['data'] == data && a['status'] == 'confirmado').toList();
    return base.where((hora) {
      final ini = _minutosDoHorario(hora)!;
      final fim = ini + duracao;
      for (final a in ocupados) {
        final oIni = _minutosDoHorario((a['hora_inicio'] ?? '').toString());
        final oFim = _minutosDoHorario((a['hora_fim'] ?? '').toString());
        if (oIni == null || oFim == null || oFim <= oIni) continue;
        if (ini < oFim && fim > oIni) return false;
      }
      return true;
    }).toList();
  }

  DateTime? _lerData(String data) {
    final m = RegExp(r'^(\d{4})-(\d{2})-(\d{2})$').firstMatch(data);
    if (m == null) return null;
    return DateTime(int.parse(m.group(1)!), int.parse(m.group(2)!), int.parse(m.group(3)!));
  }

  Map<String, dynamic>? _itemDoAgente(Map<String, dynamic> agente, String itemId) {
    return itens.values.where((i) => i['id'] == itemId && i['agente_id'] == agente['id'] && i['ativo'] != false).firstOrNull;
  }

  http.Response _horariosWidget(Map<String, dynamic> agente, String itemId, String data) {
    if (!_agendamentoHabilitado(agente)) {
      return _erro(409, 'agendamento_indisponivel', 'Este agente não está com a agenda aberta para agendamento.');
    }
    final item = _itemDoAgente(agente, itemId);
    if (item == null) return _erro(404, 'item_nao_encontrado', 'Serviço ou produto não encontrado no catálogo do agente.');
    final duracao = _duracaoAgendavel(item);
    if (duracao == null) {
      return _erro(422, 'validacao', 'Dados inválidos.', {'item_id': 'Este item não pode ser agendado (é preciso ter duração em minutos ou horas).'});
    }
    final diaData = _lerData(data);
    if (diaData == null) return _erro(422, 'validacao', 'Dados inválidos.', {'data': 'Informe a data no formato AAAA-MM-DD.'});
    final horarios = _slotsLivres(agente, diaData, data, duracao, DateTime.now());
    return _json(200, {'data': data, 'item_id': itemId, 'duracao_minutos': duracao, 'horarios': horarios});
  }

  http.Response _agendarWidget(Map<String, dynamic> agente, Map<String, dynamic> dados) {
    if (!_agendamentoHabilitado(agente)) {
      return _erro(409, 'agendamento_indisponivel', 'Este agente não está com a agenda aberta para agendamento.');
    }
    final itemId = (dados['item_id'] ?? '').toString().trim();
    final item = _itemDoAgente(agente, itemId);
    if (item == null) return _erro(404, 'item_nao_encontrado', 'Serviço ou produto não encontrado no catálogo do agente.');
    final duracao = _duracaoAgendavel(item);
    if (duracao == null) {
      return _erro(422, 'validacao', 'Dados inválidos.', {'item_id': 'Este item não pode ser agendado (é preciso ter duração em minutos ou horas).'});
    }
    final data = (dados['data'] ?? '').toString().trim();
    final hora = (dados['hora_inicio'] ?? '').toString().trim();
    final nome = (dados['cliente_nome'] ?? '').toString().trim();
    final contato = (dados['cliente_contato'] ?? '').toString().trim();
    final observacao = (dados['observacao'] ?? '').toString().trim();
    final campos = <String, String>{};
    DateTime? diaData;
    if (data.isEmpty) {
      campos['data'] = 'Informe a data (AAAA-MM-DD).';
    } else {
      diaData = _lerData(data);
      if (diaData == null) campos['data'] = 'Informe a data no formato AAAA-MM-DD.';
    }
    if (_minutosDoHorario(hora) == null) campos['hora_inicio'] = 'Informe o horário no formato HH:MM.';
    if (nome.isEmpty) campos['cliente_nome'] = 'Informe seu nome.';
    if (contato.isEmpty) campos['cliente_contato'] = 'Informe um contato (WhatsApp ou e-mail).';
    if (campos.isNotEmpty) return _erro(422, 'validacao', 'Dados inválidos.', campos);
    final agora = DateTime.now();
    final hoje = DateTime(agora.year, agora.month, agora.day);
    if (diaData!.isBefore(hoje)) return _erro(422, 'validacao', 'Dados inválidos.', {'data': 'Escolha uma data a partir de hoje.'});
    final regras = (agente['regras'] as Map).cast<String, dynamic>();
    if (!_slotsBase(regras, diaData, duracao, agora).contains(hora)) {
      return _erro(422, 'validacao', 'Dados inválidos.', {'hora_inicio': 'Horário fora do funcionamento ou incompatível com a duração do serviço.'});
    }
    if (!_slotsLivres(agente, diaData, data, duracao, agora).contains(hora)) {
      return _erro(409, 'horario_indisponivel', 'Este horário não está mais disponível. Escolha outro.');
    }
    final inicioMin = _minutosDoHorario(hora)!;
    final novo = <String, dynamic>{
      'id': 'agd-${_proximo()}',
      'agente_id': agente['id'],
      'item_id': item['id'],
      'item_nome': item['nome'],
      'cliente_nome': nome,
      'cliente_contato': contato,
      'data': data,
      'hora_inicio': hora,
      'hora_fim': _formatarMinutos(inicioMin + duracao),
      'status': 'confirmado',
      'observacao': observacao,
      'criado_em': _iso(agora),
    };
    agendamentos.add(novo);
    return _json(201, novo);
  }

  // -------------------------------------------------------------------------
  // Validações e normalizações (espelham o backend)
  // -------------------------------------------------------------------------

  Map<String, String>? _validarAgente(Map<String, dynamic> dados) {
    final campos = <String, String>{};
    final nome = (dados['nome'] ?? '').toString().trim();
    if (nome.isEmpty) campos['nome'] = 'Informe o nome do agente.';
    final regras = dados['regras'] is Map ? (dados['regras'] as Map).cast<String, dynamic>() : <String, dynamic>{};
    final realiza = regras['realiza_agendamentos'] == true;
    final gerencia = regras['gerencia_agenda'] == true;
    final vende = regras['vende_produtos'] == true;
    if (realiza) {
      final modalidades = (regras['modalidades'] as List? ?? const []).map((m) => m.toString()).toList();
      if (modalidades.isEmpty) campos['regras.modalidades'] = 'Selecione ao menos uma modalidade de atendimento.';
    }
    if (!realiza && gerencia) {
      campos['regras.gerencia_agenda'] = 'Para gerenciar a agenda é necessário realizar agendamentos.';
    }
    if (vende) {
      final tipos = (regras['tipos_produto'] as List? ?? const []).map((t) => t.toString()).toList();
      const permitidos = {'produto_fisico', 'produto_virtual', 'imovel'};
      if (tipos.any((t) => !permitidos.contains(t))) {
        campos['regras.tipos_produto'] = 'Tipo de produto inválido.';
      }
    }
    return campos.isEmpty ? null : campos;
  }

  Map<String, dynamic> _normalizarRegras(Map<String, dynamic> regras) {
    final realiza = regras['realiza_agendamentos'] == true;
    final vende = regras['vende_produtos'] == true;
    final saida = <String, dynamic>{
      'realiza_agendamentos': realiza,
      'modalidades': realiza ? (regras['modalidades'] as List? ?? const []).map((m) => m.toString()).toList() : <String>[],
      'gerencia_agenda': realiza && regras['gerencia_agenda'] == true,
      'dias_funcionamento': <int>[],
      'horarios_por_dia': <String, dynamic>{},
      'vende_produtos': vende,
      'tipos_produto': vende ? (regras['tipos_produto'] as List? ?? const []).map((t) => t.toString()).toList() : <String>[],
      'regras_limite': (regras['regras_limite'] ?? '').toString().trim(),
    };
    if (saida['gerencia_agenda'] == true) {
      final dias = (regras['dias_funcionamento'] as List? ?? const []).map((d) => (d as num).toInt()).toList()..sort();
      saida['dias_funcionamento'] = dias;
      final horarios = regras['horarios_por_dia'] is Map ? (regras['horarios_por_dia'] as Map).cast<String, dynamic>() : <String, dynamic>{};
      saida['horarios_por_dia'] = {
        for (final dia in dias)
          if (horarios['$dia'] != null) '$dia': horarios['$dia'],
      };
    }
    return saida;
  }

  bool _exigeDuracao(String tipo) => tipo == 'servico' || tipo == 'produto_virtual';

  Map<String, String>? _validarItem(Map<String, dynamic> agente, Map<String, dynamic> dados) {
    final campos = <String, String>{};
    final nome = (dados['nome'] ?? '').toString().trim();
    final tipo = (dados['tipo'] ?? '').toString();
    final preco = dados['preco_centavos'];
    final duracao = dados['duracao'];
    if (nome.isEmpty) campos['nome'] = 'Informe o nome do item.';
    const tipos = {'servico', 'produto_fisico', 'produto_virtual', 'imovel'};
    if (!tipos.contains(tipo)) {
      campos['tipo'] = 'Tipo deve ser servico, produto_fisico, produto_virtual ou imovel.';
    } else {
      final regras = (agente['regras'] as Map).cast<String, dynamic>();
      if (tipo == 'servico' && regras['realiza_agendamentos'] != true) {
        campos['tipo'] = 'O agente não está configurado para atendimentos/agendamentos.';
      }
      if (tipo != 'servico') {
        if (regras['vende_produtos'] != true) {
          campos['tipo'] = 'O agente não está configurado para venda de produtos.';
        } else {
          final habilitados = (regras['tipos_produto'] as List? ?? const []).map((t) => t.toString()).toList();
          if (habilitados.isNotEmpty && !habilitados.contains(tipo)) {
            campos['tipo'] = 'Tipo de produto não habilitado nas regras do agente.';
          }
        }
      }
    }
    if (preco is! num || preco < 0) campos['preco_centavos'] = 'Informe um preço válido.';
    if (_exigeDuracao(tipo) && (duracao is! num || duracao <= 0)) {
      campos['duracao'] = 'Informe uma duração maior que zero.';
    }
    final link = (dados['link'] ?? '').toString().trim();
    if (link.isNotEmpty && !link.startsWith('http://') && !link.startsWith('https://')) {
      campos['link'] = 'Informe um link http(s) válido.';
    }
    return campos.isEmpty ? null : campos;
  }

  Map<String, dynamic> _montarItem(String agenteId, Map<String, dynamic> dados, {required String id}) {
    final tipo = (dados['tipo'] ?? '').toString();
    final duracao = _exigeDuracao(tipo) ? (dados['duracao'] as num).toInt() : null;
    final unidade = _exigeDuracao(tipo)
        ? (tipo == 'produto_virtual' ? 'dia' : (dados['duracao_unidade'] ?? 'minuto').toString())
        : '';
    return {
      'id': id,
      'agente_id': agenteId,
      'nome': (dados['nome'] ?? '').toString().trim(),
      'tipo': tipo,
      'preco_centavos': (dados['preco_centavos'] as num).toInt(),
      'duracao': duracao,
      'duracao_unidade': unidade,
      'link': (dados['link'] ?? '').toString().trim(),
      'ativo': dados['ativo'] != false,
      'criado_em': _iso(DateTime.now()),
      'atualizado_em': _iso(DateTime.now()),
    };
  }
}
