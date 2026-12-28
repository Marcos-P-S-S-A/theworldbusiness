import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:theworldbusiness/core/armazenamento.dart';
import 'package:theworldbusiness/core/erros.dart';
import 'package:theworldbusiness/estado/providers.dart';

import 'apoio/app_teste.dart';
import 'apoio/servidor_fake.dart';

String _dataIso(DateTime data) =>
    '${data.year.toString().padLeft(4, '0')}-${data.month.toString().padLeft(2, '0')}-${data.day.toString().padLeft(2, '0')}';

/// Próximo dia útil daqui a 3 dias (garante que todos os horários estão no futuro e dentro das datas exibidas no app).
DateTime _diaUtilFuturo() {
  final agora = DateTime.now();
  var dia = DateTime(agora.year, agora.month, agora.day).add(const Duration(days: 3));
  while (dia.weekday > 5) {
    dia = dia.add(const Duration(days: 1));
  }
  return dia;
}

void main() {
  testWidgets('cliente abre o convite, vê o catálogo, conversa e agenda um horário', (tester) async {
    usarJanelaAlta(tester);
    final servidor = ServidorFake();
    final armazenamento = ArmazenamentoMemoria();
    await servidor.prepararSessaoComEmpresa(armazenamento, comAgente: true);
    // O cliente não faz login: remove os tokens para o app abrir na tela de login.
    await armazenamento.remover('access_token');
    await armazenamento.remover('refresh_token');
    final agenteId = servidor.agentes.values.single['id'] as String;
    final itemCorte = servidor.criarItemTeste(agenteId: agenteId, nome: 'Corte masculino', precoCentavos: 4500, duracao: 40);
    servidor.criarItemTeste(agenteId: agenteId, nome: 'Camiseta', tipo: 'produto_fisico', precoCentavos: 5990);
    servidor.criarItemTeste(agenteId: agenteId, nome: 'Serviço antigo', precoCentavos: 1000, duracao: 60, ativo: false);
    servidor.publicarComAssinatura(agenteId);
    final chave = servidor.chaveWidgetDoAgente(agenteId);
    final dia = _diaUtilFuturo();
    final data = _dataIso(dia);

    await abrirApp(tester, servidor, armazenamento);
    expect(find.text('Entrar'), findsOneWidget);

    // Entrada da área do cliente.
    await tocar(tester, find.byKey(const Key('login-sou-cliente')));
    expect(find.text('Área do cliente'), findsOneWidget);
    await tocar(tester, find.byKey(const Key('cliente-abrir')));
    expect(find.textContaining('Informe o código do convite'), findsOneWidget);

    // Cola um link com a chave do convite.
    await digitar(tester, find.byKey(const Key('cliente-convite')), 'https://barbearia.exemplo.com/widget.js?chave=$chave');
    await tocar(tester, find.byKey(const Key('cliente-abrir')));

    // Vitrine: agente, empresa, abas e catálogo (só itens ativos).
    expect(find.text('Bia'), findsOneWidget);
    expect(find.text('Barbearia da Ana'), findsOneWidget);
    expect(find.text('Catálogo'), findsWidgets);
    expect(find.text('Conversar'), findsOneWidget);
    expect(find.widgetWithText(Tab, 'Agendar'), findsOneWidget);
    expect(find.text('Corte masculino'), findsOneWidget);
    expect(find.textContaining('R\$ 45,00'), findsOneWidget);
    expect(find.text('Camiseta'), findsOneWidget);
    expect(find.text('Serviço antigo'), findsNothing);

    // Aba Conversar: envia mensagem e recebe a resposta do agente.
    await tocar(tester, find.widgetWithText(Tab, 'Conversar'));
    expect(find.textContaining('Envie uma mensagem para conversar com Bia'), findsOneWidget);
    await digitar(tester, find.byKey(const Key('cliente-mensagem')), 'Quanto custa o corte?');
    await tocar(tester, find.byKey(const Key('cliente-enviar')));
    expect(find.text('Resposta de Bia para: Quanto custa o corte?'), findsOneWidget);
    expect(servidor.chamadas.where((c) => c == 'POST /v1/widget/$chave/mensagens').length, 1);
    expect(servidor.chamadas, contains('GET /v1/widget/$chave'));

    // Aba Agendar: escolhe o dia, o horário, preenche nome/contato e confirma.
    await tocar(tester, find.widgetWithText(Tab, 'Agendar'));
    expect(find.text('Agendar horário'), findsOneWidget);
    await tocar(tester, find.byKey(Key('agendar-data-$data')));
    expect(find.byKey(const Key('agendar-hora-09:00')), findsOneWidget);
    expect(find.byKey(const Key('agendar-hora-12:20')), findsNothing);
    expect(find.byKey(const Key('agendar-hora-12:00')), findsNothing);
    await tocar(tester, find.byKey(const Key('agendar-hora-09:00')));

    // Sem nome/contato: validação local.
    await tocar(tester, find.byKey(const Key('agendar-confirmar')));
    expect(find.textContaining('Informe seu nome e um contato'), findsOneWidget);
    expect(servidor.agendamentos, isEmpty);

    await digitar(tester, find.byKey(const Key('agendar-nome')), 'Carlos Silva');
    await digitar(tester, find.byKey(const Key('agendar-contato')), '(11) 98888-7777');
    await tocar(tester, find.byKey(const Key('agendar-confirmar')));
    expect(find.text('Horário marcado!'), findsOneWidget);
    expect(find.text('Corte masculino'), findsOneWidget);
    expect(find.textContaining('09:00 (até 09:40)'), findsOneWidget);
    expect(find.text('Em nome de Carlos Silva'), findsOneWidget);
    final agendado = servidor.agendamentos.single;
    expect(agendado['item_id'], itemCorte['id']);
    expect(agendado['item_nome'], 'Corte masculino');
    expect(agendado['data'], data);
    expect(agendado['hora_inicio'], '09:00');
    expect(agendado['hora_fim'], '09:40');
    expect(agendado['cliente_nome'], 'Carlos Silva');
    expect(agendado['cliente_contato'], '(11) 98888-7777');
    expect(agendado['status'], 'confirmado');

    // Outro agendamento: o horário 09:00 já não aparece (ficou ocupado).
    await tocar(tester, find.byKey(const Key('agendar-outro')));
    await tocar(tester, find.byKey(Key('agendar-data-$data')));
    expect(find.byKey(const Key('agendar-hora-09:00')), findsNothing);
    expect(find.byKey(const Key('agendar-hora-09:40')), findsOneWidget);
    await encerrar(tester);
  });

  testWidgets('convite com código desconhecido mostra mensagem amigável', (tester) async {
    usarJanelaAlta(tester);
    final servidor = ServidorFake();
    final armazenamento = ArmazenamentoMemoria();
    await abrirApp(tester, servidor, armazenamento);

    await tocar(tester, find.byKey(const Key('login-sou-cliente')));
    await digitar(tester, find.byKey(const Key('cliente-convite')), 'f' * 64);
    await tocar(tester, find.byKey(const Key('cliente-abrir')));

    expect(find.text('Atendimento não encontrado. Confira o link ou o código do convite.'), findsOneWidget);
    expect(find.text('Tentar novamente'), findsOneWidget);
    await encerrar(tester);
  });

  testWidgets('agente ainda não publicado aparece como indisponível para o cliente', (tester) async {
    usarJanelaAlta(tester);
    final servidor = ServidorFake();
    final armazenamento = ArmazenamentoMemoria();
    await servidor.prepararSessaoComEmpresa(armazenamento, comAgente: true);
    await armazenamento.remover('access_token');
    await armazenamento.remover('refresh_token');
    final agenteId = servidor.agentes.values.single['id'] as String;
    final chave = servidor.chaveWidgetDoAgente(agenteId);
    await abrirApp(tester, servidor, armazenamento);

    await tocar(tester, find.byKey(const Key('login-sou-cliente')));
    await digitar(tester, find.byKey(const Key('cliente-convite')), chave);
    await tocar(tester, find.byKey(const Key('cliente-abrir')));

    expect(find.text('Este atendimento ainda não está disponível. Tente novamente mais tarde.'), findsOneWidget);
    await encerrar(tester);
  });

  testWidgets('sem agenda aberta, o cliente só vê Catálogo e Conversar', (tester) async {
    usarJanelaAlta(tester);
    final servidor = ServidorFake();
    final armazenamento = ArmazenamentoMemoria();
    await servidor.prepararSessaoComEmpresa(armazenamento, comAgente: true);
    await armazenamento.remover('access_token');
    await armazenamento.remover('refresh_token');
    final agenteId = servidor.agentes.values.single['id'] as String;
    (servidor.agentes[agenteId]!['regras'] as Map)['gerencia_agenda'] = false;
    servidor.criarItemTeste(agenteId: agenteId, nome: 'Corte masculino', duracao: 40);
    servidor.publicarComAssinatura(agenteId);
    final chave = servidor.chaveWidgetDoAgente(agenteId);
    await abrirApp(tester, servidor, armazenamento);

    await tocar(tester, find.byKey(const Key('login-sou-cliente')));
    await digitar(tester, find.byKey(const Key('cliente-convite')), chave);
    await tocar(tester, find.byKey(const Key('cliente-abrir')));

    expect(find.text('Catálogo'), findsWidgets);
    expect(find.text('Conversar'), findsOneWidget);
    expect(find.widgetWithText(Tab, 'Agendar'), findsNothing);
    await encerrar(tester);
  });

  test('API do cliente: vitrine, horários, agendamento com conflito e conversa', () async {
    final servidor = ServidorFake();
    final armazenamento = ArmazenamentoMemoria();
    final container = ProviderContainer(
      overrides: [
        armazenamentoProvider.overrideWithValue(armazenamento),
        httpClientProvider.overrideWithValue(servidor.cliente),
      ],
    );
    addTearDown(container.dispose);
    final api = container.read(apiProvider);

    await servidor.prepararSessaoComEmpresa(armazenamento, comAgente: true);
    final agenteId = servidor.agentes.values.single['id'] as String;
    final item = servidor.criarItemTeste(agenteId: agenteId, nome: 'Corte masculino', precoCentavos: 4500, duracao: 40);
    servidor.criarItemTeste(agenteId: agenteId, nome: 'Camiseta', tipo: 'produto_fisico', precoCentavos: 5990);
    final chave = servidor.chaveWidgetDoAgente(agenteId);
    final data = _dataIso(_diaUtilFuturo());

    // Antes de publicar/assinar o gating responde 403 (agente em rascunho).
    await expectLater(
      api.abrirVitrine(chave),
      throwsA(isA<ApiException>().having((e) => e.codigo, 'codigo', 'agente_nao_publicado')),
    );

    servidor.publicarComAssinatura(agenteId);
    final vitrine = await api.abrirVitrine(chave);
    expect(vitrine.agenteNome, 'Bia');
    expect(vitrine.empresaNome, 'Barbearia da Ana');
    expect(vitrine.catalogo.map((i) => i.nome), ['Corte masculino', 'Camiseta']);
    expect(vitrine.podeAgendar, isTrue);
    expect(vitrine.itensAgendaveis.single.nome, 'Corte masculino');
    expect(vitrine.itensAgendaveis.single.duracaoMinutos, 40);

    final disponibilidade = await api.horariosWidget(chave, item['id'] as String, data);
    expect(disponibilidade.duracaoMinutos, 40);
    expect(disponibilidade.horarios, ['09:00', '09:40', '10:20', '11:00', '13:00', '13:40', '14:20', '15:00', '15:40', '16:20', '17:00']);

    final agendamento = await api.agendarWidget(chave,
        itemId: item['id'] as String, data: data, horaInicio: '09:00', clienteNome: 'Carlos', clienteContato: '11988887777');
    expect(agendamento.itemNome, 'Corte masculino');
    expect(agendamento.horaInicio, '09:00');
    expect(agendamento.horaFim, '09:40');
    expect(agendamento.status, 'confirmado');

    // Mesmo horário de novo: 409 horario_indisponivel.
    await expectLater(
      api.agendarWidget(chave, itemId: item['id'] as String, data: data, horaInicio: '09:00', clienteNome: 'Dora', clienteContato: 'dora@exemplo.com'),
      throwsA(isA<ApiException>().having((e) => e.codigo, 'codigo', 'horario_indisponivel')),
    );
    // Horário fora da grade: 422 com campo hora_inicio.
    await expectLater(
      api.agendarWidget(chave, itemId: item['id'] as String, data: data, horaInicio: '09:10', clienteNome: 'Dora', clienteContato: 'dora@exemplo.com'),
      throwsA(isA<ApiException>().having((e) => e.campo('hora_inicio'), 'campo hora_inicio', isNotNull)),
    );
    final depois = await api.horariosWidget(chave, item['id'] as String, data);
    expect(depois.horarios.contains('09:00'), isFalse);
    expect(depois.horarios.length, 10);

    // Item sem duração não é agendável (422 no campo item_id).
    final camiseta = vitrine.catalogo.firstWhere((i) => i.nome == 'Camiseta');
    expect(camiseta.agendavel, isFalse);
    await expectLater(
      api.horariosWidget(chave, camiseta.id, data),
      throwsA(isA<ApiException>().having((e) => e.campo('item_id'), 'campo item_id', isNotNull)),
    );

    // Conversa pelo widget.
    final resposta = await api.conversarWidget(chave, 'app-visitante', 'Olá');
    expect(resposta, 'Resposta de Bia para: Olá');

    // Chave desconhecida.
    await expectLater(
      api.abrirVitrine('f' * 64),
      throwsA(isA<ApiException>().having((e) => e.codigo, 'codigo', 'widget_nao_encontrado')),
    );
  });
}
