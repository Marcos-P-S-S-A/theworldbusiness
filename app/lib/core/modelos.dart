/// Modelos de dados do TheWorldBusiness (espelham o JSON da API Go).
library;

Map<String, dynamic> mapaJson(dynamic valor) {
  if (valor is Map<String, dynamic>) return valor;
  if (valor is Map) return valor.cast<String, dynamic>();
  return const <String, dynamic>{};
}

List<dynamic> listaJson(dynamic valor) => valor is List ? valor : const [];

int? inteiroJson(dynamic valor) {
  if (valor == null) return null;
  if (valor is int) return valor;
  if (valor is num) return valor.toInt();
  if (valor is String) return int.tryParse(valor);
  return null;
}

String textoJson(dynamic valor) => valor == null ? '' : valor.toString();

DateTime? dataJson(dynamic valor) {
  if (valor == null) return null;
  final texto = valor.toString().trim();
  if (texto.isEmpty) return null;
  return DateTime.tryParse(texto)?.toLocal();
}

List<String> listaTextos(dynamic valor) =>
    listaJson(valor).map((e) => e.toString()).toList();

List<int> listasInteiros(dynamic valor) =>
    listaJson(valor).map((e) => inteiroJson(e) ?? 0).toList();

// ---------------------------------------------------------------------------
// Autenticação e empresa
// ---------------------------------------------------------------------------

class Usuario {
  const Usuario({
    required this.id,
    required this.nome,
    required this.email,
    required this.papel,
  });

  final String id;
  final String nome;
  final String email;
  final String papel;

  factory Usuario.deJson(dynamic json) {
    final mapa = mapaJson(json);
    return Usuario(
      id: textoJson(mapa['id']),
      nome: textoJson(mapa['nome']),
      email: textoJson(mapa['email']),
      papel: textoJson(mapa['papel']),
    );
  }
}

class Sessao {
  const Sessao({
    required this.usuario,
    required this.accessToken,
    required this.refreshToken,
    this.expiraEm,
  });

  final Usuario usuario;
  final String accessToken;
  final String refreshToken;
  final DateTime? expiraEm;

  factory Sessao.deJson(dynamic json) {
    final mapa = mapaJson(json);
    return Sessao(
      usuario: Usuario.deJson(mapa['usuario']),
      accessToken: textoJson(mapa['access_token']),
      refreshToken: textoJson(mapa['refresh_token']),
      expiraEm: dataJson(mapa['expira_em']),
    );
  }
}

class Empresa {
  const Empresa({
    required this.id,
    required this.nome,
    required this.segmentoCnae,
    required this.estado,
    required this.municipios,
  });

  final String id;
  final String nome;
  final String segmentoCnae;
  final String estado;
  final List<String> municipios;

  factory Empresa.deJson(dynamic json) {
    final mapa = mapaJson(json);
    return Empresa(
      id: textoJson(mapa['id']),
      nome: textoJson(mapa['nome']),
      segmentoCnae: textoJson(mapa['segmento_cnae']),
      estado: textoJson(mapa['estado']),
      municipios: listaTextos(mapa['municipios']),
    );
  }
}

class EntradaEmpresa {
  const EntradaEmpresa({
    required this.nome,
    required this.segmentoCnae,
    required this.estado,
    this.municipios = const [],
  });

  final String nome;
  final String segmentoCnae;
  final String estado;
  final List<String> municipios;

  Map<String, dynamic> paraJson() => {
        'nome': nome,
        'segmento_cnae': segmentoCnae,
        'estado': estado,
        'municipios': municipios,
      };
}

// ---------------------------------------------------------------------------
// Agente e regras
// ---------------------------------------------------------------------------

class HorarioDia {
  const HorarioDia({
    required this.abertura,
    required this.fechamento,
    this.intervaloInicio = '',
    this.intervaloFim = '',
  });

  final String abertura;
  final String fechamento;
  final String intervaloInicio;
  final String intervaloFim;

  factory HorarioDia.deJson(dynamic json) {
    final mapa = mapaJson(json);
    return HorarioDia(
      abertura: textoJson(mapa['abertura']),
      fechamento: textoJson(mapa['fechamento']),
      intervaloInicio: textoJson(mapa['intervalo_inicio']),
      intervaloFim: textoJson(mapa['intervalo_fim']),
    );
  }

  Map<String, dynamic> paraJson() => {
        'abertura': abertura,
        'fechamento': fechamento,
        if (intervaloInicio.isNotEmpty) 'intervalo_inicio': intervaloInicio,
        if (intervaloFim.isNotEmpty) 'intervalo_fim': intervaloFim,
      };

  HorarioDia copyWith({
    String? abertura,
    String? fechamento,
    String? intervaloInicio,
    String? intervaloFim,
  }) {
    return HorarioDia(
      abertura: abertura ?? this.abertura,
      fechamento: fechamento ?? this.fechamento,
      intervaloInicio: intervaloInicio ?? this.intervaloInicio,
      intervaloFim: intervaloFim ?? this.intervaloFim,
    );
  }
}

class Regras {
  const Regras({
    this.realizaAgendamentos = false,
    this.modalidades = const [],
    this.gerenciaAgenda = false,
    this.diasFuncionamento = const [],
    this.horariosPorDia = const {},
    this.vendeProdutos = false,
    this.tiposProduto = const [],
    this.regrasLimite = '',
  });

  /// Modelo inicial de um agente novo (segunda a sexta, 09:00-18:00 com intervalo).
  factory Regras.inicial() {
    return Regras(
      realizaAgendamentos: true,
      modalidades: const ['local_atendimento'],
      gerenciaAgenda: true,
      diasFuncionamento: const [0, 1, 2, 3, 4],
      horariosPorDia: {
        for (final dia in [0, 1, 2, 3, 4])
          '$dia': const HorarioDia(
            abertura: '09:00',
            fechamento: '18:00',
            intervaloInicio: '12:00',
            intervaloFim: '13:00',
          ),
      },
    );
  }

  final bool realizaAgendamentos;
  final List<String> modalidades;
  final bool gerenciaAgenda;
  final List<int> diasFuncionamento;
  final Map<String, HorarioDia> horariosPorDia;
  final bool vendeProdutos;
  final List<String> tiposProduto;
  final String regrasLimite;

  factory Regras.deJson(dynamic json) {
    final mapa = mapaJson(json);
    final horarios = <String, HorarioDia>{};
    final horariosJson = mapaJson(mapa['horarios_por_dia']);
    horariosJson.forEach((chave, valor) {
      horarios[chave] = HorarioDia.deJson(valor);
    });
    return Regras(
      realizaAgendamentos: mapa['realiza_agendamentos'] == true,
      modalidades: listaTextos(mapa['modalidades']),
      gerenciaAgenda: mapa['gerencia_agenda'] == true,
      diasFuncionamento: listasInteiros(mapa['dias_funcionamento']),
      horariosPorDia: horarios,
      vendeProdutos: mapa['vende_produtos'] == true,
      tiposProduto: listaTextos(mapa['tipos_produto']),
      regrasLimite: textoJson(mapa['regras_limite']),
    );
  }

  Map<String, dynamic> paraJson() => {
        'realiza_agendamentos': realizaAgendamentos,
        'modalidades': modalidades,
        'gerencia_agenda': gerenciaAgenda,
        'dias_funcionamento': diasFuncionamento,
        'horarios_por_dia': {
          for (final entrada in horariosPorDia.entries)
            entrada.key: entrada.value.paraJson(),
        },
        'vende_produtos': vendeProdutos,
        'tipos_produto': tiposProduto,
        'regras_limite': regrasLimite,
      };

  Regras copyWith({
    bool? realizaAgendamentos,
    List<String>? modalidades,
    bool? gerenciaAgenda,
    List<int>? diasFuncionamento,
    Map<String, HorarioDia>? horariosPorDia,
    bool? vendeProdutos,
    List<String>? tiposProduto,
    String? regrasLimite,
  }) {
    return Regras(
      realizaAgendamentos: realizaAgendamentos ?? this.realizaAgendamentos,
      modalidades: modalidades ?? this.modalidades,
      gerenciaAgenda: gerenciaAgenda ?? this.gerenciaAgenda,
      diasFuncionamento: diasFuncionamento ?? this.diasFuncionamento,
      horariosPorDia: horariosPorDia ?? this.horariosPorDia,
      vendeProdutos: vendeProdutos ?? this.vendeProdutos,
      tiposProduto: tiposProduto ?? this.tiposProduto,
      regrasLimite: regrasLimite ?? this.regrasLimite,
    );
  }
}

class Agente {
  const Agente({
    required this.id,
    required this.empresaId,
    required this.nome,
    required this.apresentacao,
    required this.regras,
    this.nomeResponsavel = '',
    this.whatsappResponsavel = '',
    this.whatsappTransferencia = '',
    this.manualPdfNome = '',
    this.status = 'rascunho',
  });

  final String id;
  final String empresaId;
  final String nome;
  final String apresentacao;
  final Regras regras;
  final String nomeResponsavel;
  final String whatsappResponsavel;
  final String whatsappTransferencia;
  final String manualPdfNome;
  final String status;

  bool get publicado => status == 'publicado';
  bool get suspenso => status == 'suspenso';

  factory Agente.deJson(dynamic json) {
    final mapa = mapaJson(json);
    return Agente(
      id: textoJson(mapa['id']),
      empresaId: textoJson(mapa['empresa_id']),
      nome: textoJson(mapa['nome']),
      apresentacao: textoJson(mapa['apresentacao']),
      regras: Regras.deJson(mapa['regras']),
      nomeResponsavel: textoJson(mapa['nome_responsavel']),
      whatsappResponsavel: textoJson(mapa['whatsapp_responsavel']),
      whatsappTransferencia: textoJson(mapa['whatsapp_transferencia']),
      manualPdfNome: textoJson(mapa['manual_pdf_nome']),
      status: textoJson(mapa['status']),
    );
  }

  Agente copyWith({
    String? nome,
    String? apresentacao,
    Regras? regras,
    String? nomeResponsavel,
    String? whatsappResponsavel,
    String? whatsappTransferencia,
    String? manualPdfNome,
    String? status,
  }) {
    return Agente(
      id: id,
      empresaId: empresaId,
      nome: nome ?? this.nome,
      apresentacao: apresentacao ?? this.apresentacao,
      regras: regras ?? this.regras,
      nomeResponsavel: nomeResponsavel ?? this.nomeResponsavel,
      whatsappResponsavel: whatsappResponsavel ?? this.whatsappResponsavel,
      whatsappTransferencia: whatsappTransferencia ?? this.whatsappTransferencia,
      manualPdfNome: manualPdfNome ?? this.manualPdfNome,
      status: status ?? this.status,
    );
  }

  EntradaAgente paraEntrada() {
    return EntradaAgente(
      nome: nome,
      apresentacao: apresentacao,
      regras: regras,
      nomeResponsavel: nomeResponsavel,
      whatsappResponsavel: whatsappResponsavel,
      whatsappTransferencia: whatsappTransferencia,
    );
  }
}

class EntradaAgente {
  const EntradaAgente({
    required this.nome,
    this.apresentacao = '',
    this.regras = const Regras(),
    this.nomeResponsavel = '',
    this.whatsappResponsavel = '',
    this.whatsappTransferencia = '',
  });

  final String nome;
  final String apresentacao;
  final Regras regras;
  final String nomeResponsavel;
  final String whatsappResponsavel;
  final String whatsappTransferencia;

  Map<String, dynamic> paraJson() => {
        'nome': nome,
        'apresentacao': apresentacao,
        'regras': regras.paraJson(),
        'nome_responsavel': nomeResponsavel,
        'whatsapp_responsavel': whatsappResponsavel,
        'whatsapp_transferencia': whatsappTransferencia,
      };
}

// ---------------------------------------------------------------------------
// Catálogo
// ---------------------------------------------------------------------------

class ItemCatalogo {
  const ItemCatalogo({
    required this.id,
    required this.agenteId,
    required this.nome,
    required this.tipo,
    required this.precoCentavos,
    this.duracao,
    this.duracaoUnidade = '',
    this.link = '',
    this.ativo = true,
  });

  final String id;
  final String agenteId;
  final String nome;
  final String tipo;
  final int precoCentavos;
  final int? duracao;
  final String duracaoUnidade;
  final String link;
  final bool ativo;

  factory ItemCatalogo.deJson(dynamic json) {
    final mapa = mapaJson(json);
    return ItemCatalogo(
      id: textoJson(mapa['id']),
      agenteId: textoJson(mapa['agente_id']),
      nome: textoJson(mapa['nome']),
      tipo: textoJson(mapa['tipo']),
      precoCentavos: inteiroJson(mapa['preco_centavos']) ?? 0,
      duracao: inteiroJson(mapa['duracao']),
      duracaoUnidade: textoJson(mapa['duracao_unidade']),
      link: textoJson(mapa['link']),
      ativo: mapa['ativo'] != false,
    );
  }

  EntradaItem paraEntrada() {
    return EntradaItem(
      nome: nome,
      tipo: tipo,
      precoCentavos: precoCentavos,
      duracao: duracao,
      duracaoUnidade: duracaoUnidade,
      link: link,
      ativo: ativo,
    );
  }
}

class EntradaItem {
  const EntradaItem({
    required this.nome,
    required this.tipo,
    required this.precoCentavos,
    this.duracao,
    this.duracaoUnidade = '',
    this.link = '',
    this.ativo = true,
  });

  final String nome;
  final String tipo;
  final int precoCentavos;
  final int? duracao;
  final String duracaoUnidade;
  final String link;
  final bool ativo;

  Map<String, dynamic> paraJson() => {
        'nome': nome,
        'tipo': tipo,
        'preco_centavos': precoCentavos,
        'duracao': duracao,
        'duracao_unidade': duracaoUnidade,
        'link': link,
        'ativo': ativo,
      };
}

// ---------------------------------------------------------------------------
// Assinatura e pagamentos
// ---------------------------------------------------------------------------

class Plano {
  const Plano({
    required this.codigo,
    required this.precoCentavos,
    required this.periodicidadeMeses,
  });

  final String codigo;
  final int precoCentavos;
  final int periodicidadeMeses;

  factory Plano.deJson(dynamic json) {
    final mapa = mapaJson(json);
    return Plano(
      codigo: textoJson(mapa['codigo']),
      precoCentavos: inteiroJson(mapa['preco_centavos']) ?? 0,
      periodicidadeMeses: inteiroJson(mapa['periodicidade_meses']) ?? 1,
    );
  }
}

class Pagamento {
  const Pagamento({
    required this.id,
    required this.assinaturaId,
    required this.gatewayId,
    required this.tipo,
    required this.valorCentavos,
    required this.status,
    this.pagoEm,
    this.payload = const {},
  });

  final String id;
  final String assinaturaId;
  final String gatewayId;
  final String tipo;
  final int valorCentavos;
  final String status;
  final DateTime? pagoEm;
  final Map<String, dynamic> payload;

  String get formaPagamento => textoJson(payload['forma_pagamento']);
  String get copiaECola => textoJson(payload['copia_e_cola']);
  String get txid => textoJson(payload['txid']);
  String get planoAlvo => textoJson(payload['plano']);
  String get motivo => textoJson(payload['motivo']);
  int get creditoCentavos => inteiroJson(payload['credito_centavos']) ?? 0;
  DateTime? get expiraEm => dataJson(payload['expira_em']);

  factory Pagamento.deJson(dynamic json) {
    final mapa = mapaJson(json);
    return Pagamento(
      id: textoJson(mapa['id']),
      assinaturaId: textoJson(mapa['assinatura_id']),
      gatewayId: textoJson(mapa['gateway_id']),
      tipo: textoJson(mapa['tipo']),
      valorCentavos: inteiroJson(mapa['valor_centavos']) ?? 0,
      status: textoJson(mapa['status']),
      pagoEm: dataJson(mapa['pago_em']),
      payload: mapaJson(mapa['payload']),
    );
  }
}

class Assinatura {
  const Assinatura({
    required this.id,
    required this.agenteId,
    required this.plano,
    required this.status,
    this.inicioEm,
    this.fimEm,
    this.pagamentoPendente,
  });

  final String id;
  final String agenteId;
  final String plano;
  final String status;
  final DateTime? inicioEm;
  final DateTime? fimEm;
  final Pagamento? pagamentoPendente;

  bool get ativa => status == 'ativa';

  factory Assinatura.deJson(dynamic json) {
    final mapa = mapaJson(json);
    final pendente = mapa['pagamento_pendente'];
    return Assinatura(
      id: textoJson(mapa['id']),
      agenteId: textoJson(mapa['agente_id']),
      plano: textoJson(mapa['plano']),
      status: textoJson(mapa['status']),
      inicioEm: dataJson(mapa['inicio_em']),
      fimEm: dataJson(mapa['fim_em']),
      pagamentoPendente: pendente == null ? null : Pagamento.deJson(pendente),
    );
  }
}

class PixCobranca {
  const PixCobranca({required this.txid, required this.copiaECola, this.expiraEm});

  final String txid;
  final String copiaECola;
  final DateTime? expiraEm;

  factory PixCobranca.deJson(dynamic json) {
    final mapa = mapaJson(json);
    return PixCobranca(
      txid: textoJson(mapa['txid']),
      copiaECola: textoJson(mapa['copia_e_cola']),
      expiraEm: dataJson(mapa['expira_em']),
    );
  }
}

class ResultadoIniciar {
  const ResultadoIniciar({required this.assinatura, required this.pagamento, this.pix});

  final Assinatura assinatura;
  final Pagamento pagamento;
  final PixCobranca? pix;

  factory ResultadoIniciar.deJson(dynamic json) {
    final mapa = mapaJson(json);
    return ResultadoIniciar(
      assinatura: Assinatura.deJson(mapa['assinatura']),
      pagamento: Pagamento.deJson(mapa['pagamento']),
      pix: mapa['pix'] == null ? null : PixCobranca.deJson(mapa['pix']),
    );
  }
}

// ---------------------------------------------------------------------------
// Canais
// ---------------------------------------------------------------------------

class Canal {
  const Canal({
    required this.id,
    required this.agenteId,
    required this.tipo,
    required this.status,
    required this.identificadorExterno,
  });

  final String id;
  final String agenteId;
  final String tipo;
  final String status;
  final String identificadorExterno;

  factory Canal.deJson(dynamic json) {
    final mapa = mapaJson(json);
    return Canal(
      id: textoJson(mapa['id']),
      agenteId: textoJson(mapa['agente_id']),
      tipo: textoJson(mapa['tipo']),
      status: textoJson(mapa['status']),
      identificadorExterno: textoJson(mapa['identificador_externo']),
    );
  }
}

// ---------------------------------------------------------------------------
// Experiência do cliente (vitrine pública do widget)
// ---------------------------------------------------------------------------

/// Item ativo do catálogo exposto ao cliente na vitrine pública.
class ItemVitrine {
  const ItemVitrine({
    required this.id,
    required this.nome,
    required this.tipo,
    required this.precoCentavos,
    this.duracao,
    this.duracaoUnidade = '',
    this.link = '',
  });

  final String id;
  final String nome;
  final String tipo;
  final int precoCentavos;
  final int? duracao;
  final String duracaoUnidade;
  final String link;

  /// Pode ser marcado na agenda quando tem duração em minutos ou horas.
  bool get agendavel =>
      duracao != null && duracao! > 0 && (duracaoUnidade == 'minuto' || duracaoUnidade == 'hora');

  int? get duracaoMinutos {
    if (!agendavel) return null;
    return duracaoUnidade == 'hora' ? duracao! * 60 : duracao;
  }

  factory ItemVitrine.deJson(dynamic json) {
    final mapa = mapaJson(json);
    return ItemVitrine(
      id: textoJson(mapa['id']),
      nome: textoJson(mapa['nome']),
      tipo: textoJson(mapa['tipo']),
      precoCentavos: inteiroJson(mapa['preco_centavos']) ?? 0,
      duracao: inteiroJson(mapa['duracao']),
      duracaoUnidade: textoJson(mapa['duracao_unidade']),
      link: textoJson(mapa['link']),
    );
  }
}

/// Vitrine pública do agente (retorno de `GET /v1/widget/{chave}`).
class Vitrine {
  const Vitrine({
    required this.agenteNome,
    required this.agenteApresentacao,
    required this.empresaNome,
    required this.catalogo,
    required this.agendamentoHabilitado,
    required this.diasFuncionamento,
    required this.horariosPorDia,
  });

  final String agenteNome;
  final String agenteApresentacao;
  final String empresaNome;
  final List<ItemVitrine> catalogo;
  final bool agendamentoHabilitado;
  final List<int> diasFuncionamento;
  final Map<String, HorarioDia> horariosPorDia;

  /// Há agenda aberta e ao menos um item agendável.
  bool get podeAgendar => agendamentoHabilitado && catalogo.any((item) => item.agendavel);

  List<ItemVitrine> get itensAgendaveis => catalogo.where((item) => item.agendavel).toList();

  factory Vitrine.deJson(dynamic json) {
    final mapa = mapaJson(json);
    final agenteJson = mapaJson(mapa['agente']);
    final empresaJson = mapaJson(mapa['empresa']);
    final agendaJson = mapaJson(mapa['agendamento']);
    final horarios = <String, HorarioDia>{};
    mapaJson(agendaJson['horarios_por_dia']).forEach((dia, valor) {
      horarios[dia] = HorarioDia.deJson(valor);
    });
    return Vitrine(
      agenteNome: textoJson(agenteJson['nome']),
      agenteApresentacao: textoJson(agenteJson['apresentacao']),
      empresaNome: textoJson(empresaJson['nome']),
      catalogo: listaJson(mapa['catalogo']).map(ItemVitrine.deJson).toList(),
      agendamentoHabilitado: agendaJson['habilitado'] == true,
      diasFuncionamento: listasInteiros(agendaJson['dias_funcionamento']),
      horariosPorDia: horarios,
    );
  }
}

/// Horários livres para agendar um item numa data (`GET /v1/widget/{chave}/horarios`).
class Disponibilidade {
  const Disponibilidade({
    required this.data,
    required this.itemId,
    required this.duracaoMinutos,
    required this.horarios,
  });

  final String data;
  final String itemId;
  final int duracaoMinutos;
  final List<String> horarios;

  factory Disponibilidade.deJson(dynamic json) {
    final mapa = mapaJson(json);
    return Disponibilidade(
      data: textoJson(mapa['data']),
      itemId: textoJson(mapa['item_id']),
      duracaoMinutos: inteiroJson(mapa['duracao_minutos']) ?? 0,
      horarios: listaTextos(mapa['horarios']),
    );
  }
}

/// Agendamento confirmado pelo cliente.
class AgendamentoCliente {
  const AgendamentoCliente({
    required this.id,
    required this.itemId,
    required this.itemNome,
    required this.data,
    required this.horaInicio,
    required this.horaFim,
    required this.status,
    required this.clienteNome,
  });

  final String id;
  final String itemId;
  final String itemNome;
  final String data;
  final String horaInicio;
  final String horaFim;
  final String status;
  final String clienteNome;

  factory AgendamentoCliente.deJson(dynamic json) {
    final mapa = mapaJson(json);
    return AgendamentoCliente(
      id: textoJson(mapa['id']),
      itemId: textoJson(mapa['item_id']),
      itemNome: textoJson(mapa['item_nome']),
      data: textoJson(mapa['data']),
      horaInicio: textoJson(mapa['hora_inicio']),
      horaFim: textoJson(mapa['hora_fim']),
      status: textoJson(mapa['status']),
      clienteNome: textoJson(mapa['cliente_nome']),
    );
  }
}

// ---------------------------------------------------------------------------
// Formatação e conversão de valores
// ---------------------------------------------------------------------------

/// Formata centavos como moeda brasileira: 19990 -> "R$ 199,90".
String formatarReais(int centavos) {
  final negativo = centavos < 0;
  final absoluto = centavos.abs();
  final inteiro = (absoluto ~/ 100).toString();
  final resto = (absoluto % 100).toString().padLeft(2, '0');
  final buffer = StringBuffer();
  for (var i = 0; i < inteiro.length; i++) {
    if (i > 0 && (inteiro.length - i) % 3 == 0) buffer.write('.');
    buffer.write(inteiro[i]);
  }
  return '${negativo ? '-' : ''}R\$ $buffer,$resto';
}

/// Converte um valor digitado em reais para centavos.
///
/// Aceita "199,90", "199.90", "1.798,80", "R$ 149,90" e "199". Devolve null se inválido.
int? parseCentavos(String texto) {
  var limpo = texto.replaceAll(RegExp(r'[^0-9.,-]'), '').trim();
  if (limpo.isEmpty || limpo == '-' || limpo == ',' || limpo == '.') return null;
  final negativo = limpo.startsWith('-');
  if (negativo) limpo = limpo.substring(1);
  String inteiro;
  String decimal;
  if (limpo.contains(',')) {
    final partes = limpo.split(',');
    if (partes.length > 2) return null;
    inteiro = partes[0].replaceAll('.', '');
    decimal = partes.length == 2 ? partes[1] : '';
  } else if (limpo.contains('.')) {
    final partes = limpo.split('.');
    if (partes.length == 2 && partes[1].length <= 2) {
      inteiro = partes[0];
      decimal = partes[1];
    } else if (partes.length > 2 && partes.last.length == 2) {
      // Ex.: 1.234.56 -> inválido
      return null;
    } else {
      inteiro = partes.join();
      decimal = '';
    }
  } else {
    inteiro = limpo;
    decimal = '';
  }
  if (decimal.length > 2) return null;
  final parteInteira = int.tryParse(inteiro.isEmpty ? '0' : inteiro);
  final parteDecimal = int.tryParse(decimal.padRight(2, '0'));
  if (parteInteira == null || parteDecimal == null) return null;
  final total = parteInteira * 100 + parteDecimal;
  return negativo ? -total : total;
}

/// Formata uma data como "dd/MM/aaaa" (ou string vazia se nula).
String formatarData(DateTime? data) {
  if (data == null) return '';
  final dia = data.day.toString().padLeft(2, '0');
  final mes = data.month.toString().padLeft(2, '0');
  return '$dia/$mes/${data.year}';
}

/// Formata data e hora como "dd/MM/aaaa HH:mm".
String formatarDataHora(DateTime? data) {
  if (data == null) return '';
  final hora = data.hour.toString().padLeft(2, '0');
  final minuto = data.minute.toString().padLeft(2, '0');
  return '${formatarData(data)} $hora:$minuto';
}
