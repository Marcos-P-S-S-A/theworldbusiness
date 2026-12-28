import 'package:flutter_test/flutter_test.dart';
import 'package:theworldbusiness/core/modelos.dart';

void main() {
  group('valores monetários', () {
    test('formatarReais usa o padrão brasileiro', () {
      expect(formatarReais(0), 'R\$ 0,00');
      expect(formatarReais(5), 'R\$ 0,05');
      expect(formatarReais(19990), 'R\$ 199,90');
      expect(formatarReais(179880), 'R\$ 1.798,80');
      expect(formatarReais(1234567), 'R\$ 12.345,67');
      expect(formatarReais(-4500), '-R\$ 45,00');
    });

    test('parseCentavos aceita os formatos digitados pelo usuário', () {
      expect(parseCentavos('199,90'), 19990);
      expect(parseCentavos('199.90'), 19990);
      expect(parseCentavos('R\$ 149,90'), 14990);
      expect(parseCentavos('1.798,80'), 179880);
      expect(parseCentavos('1.798,8'), 179880);
      expect(parseCentavos('45'), 4500);
      expect(parseCentavos('0,5'), 50);
      expect(parseCentavos(' 12,34 '), 1234);
      expect(parseCentavos('1.234'), 123400);
    });

    test('parseCentavos rejeita entradas inválidas', () {
      for (final invalido in ['', 'abc', ',', '.', '-', '12,345', '1.234.56', '1,2,3']) {
        expect(parseCentavos(invalido), isNull, reason: 'valor: "$invalido"');
      }
    });
  });

  group('datas', () {
    test('formatarData e formatarDataHora', () {
      expect(formatarData(null), '');
      expect(formatarData(DateTime(2026, 1, 5)), '05/01/2026');
      expect(formatarDataHora(DateTime(2026, 12, 28, 9, 7)), '28/12/2026 09:07');
    });
  });

  group('modelos da API', () {
    test('Agente e Regras fazem roundtrip do JSON', () {
      final json = {
        'id': 'ag-1',
        'empresa_id': 'e-1',
        'nome': 'Bia',
        'apresentacao': 'Atendimento da barbearia',
        'regras': {
          'realiza_agendamentos': true,
          'modalidades': ['local_atendimento', 'atendimentos_online'],
          'gerencia_agenda': true,
          'dias_funcionamento': [0, 2],
          'horarios_por_dia': {
            '0': {'abertura': '09:00', 'fechamento': '18:00', 'intervalo_inicio': '12:00', 'intervalo_fim': '13:00'},
            '2': {'abertura': '10:00', 'fechamento': '16:00'},
          },
          'vende_produtos': false,
          'tipos_produto': [],
          'regras_limite': 'Nunca prometa desconto.',
        },
        'nome_responsavel': 'Ana',
        'whatsapp_responsavel': '(11) 99999-0000',
        'whatsapp_transferencia': '+55 (11) 98888-7777',
        'manual_pdf_nome': 'manual.pdf',
        'status': 'publicado',
      };
      final agente = Agente.deJson(json);
      expect(agente.nome, 'Bia');
      expect(agente.publicado, isTrue);
      expect(agente.manualPdfNome, 'manual.pdf');
      expect(agente.regras.modalidades, ['local_atendimento', 'atendimentos_online']);
      expect(agente.regras.diasFuncionamento, [0, 2]);
      expect(agente.regras.horariosPorDia['0']?.intervaloInicio, '12:00');
      expect(agente.regras.horariosPorDia['2']?.intervaloInicio, '');
      final entrada = agente.paraEntrada();
      final regrasJson = entrada.paraJson()['regras'] as Map<String, dynamic>;
      expect(regrasJson['horarios_por_dia'], {
        '0': {'abertura': '09:00', 'fechamento': '18:00', 'intervalo_inicio': '12:00', 'intervalo_fim': '13:00'},
        '2': {'abertura': '10:00', 'fechamento': '16:00'},
      });
      expect(regrasJson['regras_limite'], 'Nunca prometa desconto.');
    });

    test('Regras.inicial é um modelo válido de segunda a sexta', () {
      final regras = Regras.inicial();
      expect(regras.realizaAgendamentos, isTrue);
      expect(regras.modalidades, ['local_atendimento']);
      expect(regras.diasFuncionamento, [0, 1, 2, 3, 4]);
      expect(regras.horariosPorDia.length, 5);
      expect(regras.horariosPorDia['4']?.abertura, '09:00');
      expect(regras.vendeProdutos, isFalse);
      final normalizada = Regras.deJson(regras.paraJson());
      expect(normalizada.diasFuncionamento, [0, 1, 2, 3, 4]);
    });

    test('Assinatura expõe o pagamento pendente com payload PIX', () {
      final assinatura = Assinatura.deJson({
        'id': 'a-1',
        'agente_id': 'ag-1',
        'plano': 'mensal',
        'status': 'pendente',
        'pagamento_pendente': {
          'id': 'p-1',
          'assinatura_id': 'a-1',
          'gateway_id': 'tx-1',
          'tipo': 'assinatura',
          'valor_centavos': 19990,
          'status': 'pendente',
          'payload': {
            'forma_pagamento': 'pix',
            'plano': 'mensal',
            'txid': 'tx-1',
            'copia_e_cola': '000201-pix',
            'expira_em': '2026-12-28T15:00:00Z',
            'credito_centavos': 0,
          },
        },
      });
      expect(assinatura.ativa, isFalse);
      final pendente = assinatura.pagamentoPendente;
      expect(pendente, isNotNull);
      expect(pendente!.formaPagamento, 'pix');
      expect(pendente.copiaECola, '000201-pix');
      expect(pendente.expiraEm, isNotNull);
      expect(pendente.valorCentavos, 19990);
    });

    test('Empresa, Plano e Canal fazem parse dos campos da API', () {
      final empresa = Empresa.deJson({'id': 'e-1', 'nome': 'Barbearia', 'segmento_cnae': '9602-5/01', 'estado': 'SP', 'municipios': ['São Paulo']});
      expect(empresa.municipios, ['São Paulo']);
      final plano = Plano.deJson({'codigo': 'anual', 'preco_centavos': 179880, 'periodicidade_meses': 12});
      expect(plano.precoCentavos, 179880);
      expect(plano.periodicidadeMeses, 12);
      final canal = Canal.deJson({'id': 'c-1', 'agente_id': 'ag-1', 'tipo': 'widget', 'status': 'conectado', 'identificador_externo': 'abc'});
      expect(canal.tipo, 'widget');
      expect(canal.identificadorExterno, 'abc');
      final resultado = ResultadoIniciar.deJson({
        'assinatura': {'id': 'a-1', 'agente_id': 'ag-1', 'plano': 'mensal', 'status': 'pendente'},
        'pagamento': {'id': 'p-1', 'assinatura_id': 'a-1', 'gateway_id': 'tx-1', 'tipo': 'assinatura', 'valor_centavos': 19990, 'status': 'pendente'},
        'pix': {'txid': 'tx-1', 'copia_e_cola': '000201'},
      });
      expect(resultado.pix?.copiaECola, '000201');
      expect(resultado.pagamento.status, 'pendente');
    });
  });
}
