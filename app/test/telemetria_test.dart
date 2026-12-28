import 'package:flutter/foundation.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:theworldbusiness/core/armazenamento.dart';
import 'package:theworldbusiness/core/firebase.dart';
import 'package:theworldbusiness/core/telemetria.dart';

import 'apoio/app_teste.dart';
import 'apoio/links_push_fakes.dart';
import 'apoio/servidor_fake.dart';
import 'apoio/telemetria_fake.dart';

String _dataIso(DateTime data) =>
    '${data.year.toString().padLeft(4, '0')}-${data.month.toString().padLeft(2, '0')}-${data.day.toString().padLeft(2, '0')}';

/// Próximo dia útil daqui a 3 dias (horários no futuro e dentro das datas exibidas no app).
DateTime _diaUtilFuturo() {
  final agora = DateTime.now();
  var dia = DateTime(agora.year, agora.month, agora.day).add(const Duration(days: 3));
  while (dia.weekday > 5) {
    dia = dia.add(const Duration(days: 1));
  }
  return dia;
}

void main() {
  testWidgets('login, telas e logout geram eventos; usuário é definido e limpo na sessão', (tester) async {
    usarJanelaAlta(tester);
    final servidor = ServidorFake();
    final armazenamento = ArmazenamentoMemoria();
    await servidor.prepararSessaoComEmpresa(armazenamento, comAgente: true);
    await armazenamento.remover('access_token');
    await armazenamento.remover('refresh_token');
    final telemetria = TelemetriaFake();
    await abrirApp(tester, servidor, armazenamento, telemetria: telemetria);

    expect(telemetria.iniciado, isTrue);
    expect(telemetria.telas, contains('login'));
    expect(telemetria.telas, isNot(contains('painel')));
    // Deslogado: nenhum usuário é associado à telemetria.
    expect(telemetria.usuarios, isEmpty);
    expect(telemetria.eventosCom(Eventos.login), isEmpty);

    await digitar(tester, find.byKey(const Key('login-email')), 'ana@exemplo.com');
    await digitar(tester, find.byKey(const Key('login-senha')), 'senha-forte-1');
    await tocar(tester, find.byKey(const Key('login-entrar')));
    expect(find.text('Painel do empresário'), findsOneWidget);

    final usuario = servidor.usuarios['ana@exemplo.com']!;
    final login = telemetria.eventosCom(Eventos.login);
    expect(login, hasLength(1));
    expect(login.single.parametros['metodo'], 'email');
    expect(telemetria.usuarios.last, usuario['id']);
    expect(telemetria.telas, contains('painel'));

    // Logout: evento, tela de login e usuário limpo.
    await tocar(tester, find.byKey(const Key('painel-sair')));
    await tester.tap(find.widgetWithText(FilledButton, 'Sair'));
    await tester.pumpAndSettle();
    expect(find.text('Entrar'), findsOneWidget);
    expect(telemetria.eventosCom(Eventos.logout), hasLength(1));
    expect(telemetria.usuarios.last, isNull);
    expect(telemetria.telas.last, 'login');
    await encerrar(tester);
  });

  testWidgets('ações do empresário no painel e no wizard geram eventos', (tester) async {
    usarJanelaAlta(tester);
    final servidor = ServidorFake();
    final armazenamento = ArmazenamentoMemoria();
    await servidor.prepararSessaoComEmpresa(armazenamento, comAgente: true);
    final agenteId = servidor.agentes.values.single['id'] as String;
    servidor.publicarComAssinatura(agenteId);
    final telemetria = TelemetriaFake();
    await abrirApp(tester, servidor, armazenamento, telemetria: telemetria);
    expect(find.text('Painel do empresário'), findsOneWidget);
    expect(telemetria.telas, contains('painel'));
    // Sessão restaurada: o usuário é associado aos eventos.
    expect(telemetria.usuarios.last, servidor.usuarioAtualId);

    // Abrir o wizard existente gera screen_view da rota nomeada.
    await tocar(tester, find.byKey(Key('agente-$agenteId')));
    expect(find.text('Passo 1 de 9 · Negócio'), findsOneWidget);
    expect(telemetria.telas, contains('wizard'));

    // Passo 1 salva a empresa (sem evento de agente); o passo 2 salva o agente e registra a etapa.
    await tocar(tester, find.byKey(const Key('wizard-continuar')));
    expect(find.text('Passo 2 de 9 · Agente'), findsOneWidget);
    expect(telemetria.eventosCom(Eventos.salvarAgente), isEmpty);
    await tocar(tester, find.byKey(const Key('wizard-continuar')));
    expect(find.text('Passo 3 de 9 · Atendimento'), findsOneWidget);
    final salvos = telemetria.eventosCom(Eventos.salvarAgente);
    expect(salvos, hasLength(1));
    expect(salvos.single.parametros['etapa'], 'Agente');

    // Voltar ao painel e despublicar/publicar o agente pelo menu de ações.
    await tocar(tester, find.byType(BackButton));
    expect(find.text('Painel do empresário'), findsOneWidget);
    expect(telemetria.telas.last, 'painel');

    await tocar(tester, find.byTooltip('Ações do agente'));
    await tester.tap(find.text('Despublicar').last);
    await tester.pumpAndSettle();
    final despublicacoes = telemetria.eventosCom(Eventos.despublicarAgente);
    expect(despublicacoes, hasLength(1));
    expect(despublicacoes.single.parametros['origem'], 'painel');
    expect(servidor.agentes[agenteId]!['status'], isNot('publicado'));
    await tester.pump(const Duration(seconds: 5));
    await tester.pumpAndSettle();

    await tocar(tester, find.byTooltip('Ações do agente'));
    await tester.tap(find.text('Publicar').last);
    await tester.pumpAndSettle();
    final publicacoes = telemetria.eventosCom(Eventos.publicarAgente);
    expect(publicacoes, hasLength(1));
    expect(publicacoes.single.parametros['origem'], 'painel');
    expect(servidor.agentes[agenteId]!['status'], 'publicado');
    await encerrar(tester);
  });

  testWidgets('cliente via deep link: abertura, mensagem e agendamento geram eventos', (tester) async {
    usarJanelaAlta(tester);
    final servidor = ServidorFake();
    final armazenamento = ArmazenamentoMemoria();
    await servidor.prepararSessaoComEmpresa(armazenamento, comAgente: true);
    await armazenamento.remover('access_token');
    await armazenamento.remover('refresh_token');
    final agenteId = servidor.agentes.values.single['id'] as String;
    servidor.criarItemTeste(agenteId: agenteId, nome: 'Corte masculino', precoCentavos: 4500, duracao: 40);
    servidor.publicarComAssinatura(agenteId);
    final chave = servidor.chaveWidgetDoAgente(agenteId);
    final data = _dataIso(_diaUtilFuturo());

    final telemetria = TelemetriaFake();
    final links = FonteLinksFake(inicial: Uri.parse('theworldbusiness://cliente/$chave'));
    await abrirApp(tester, servidor, armazenamento, links: links, telemetria: telemetria);

    // Link inicial: evento do deep link, abertura do cliente e tela registrada.
    final deepLinks = telemetria.eventosCom(Eventos.deepLinkAberto);
    expect(deepLinks, hasLength(1));
    expect(deepLinks.single.parametros['rota'], '/cliente/$chave');
    expect(telemetria.telas, contains('cliente'));
    final aberturas = telemetria.eventosCom(Eventos.abrirCliente);
    expect(aberturas, hasLength(1));
    expect(aberturas.single.parametros['origem'], 'direto');

    // Conversa.
    await tocar(tester, find.widgetWithText(Tab, 'Conversar'));
    await digitar(tester, find.byKey(const Key('cliente-mensagem')), 'Quanto custa o corte?');
    await tocar(tester, find.byKey(const Key('cliente-enviar')));
    expect(telemetria.eventosCom(Eventos.mensagemCliente), hasLength(1));

    // Agendamento.
    await tocar(tester, find.widgetWithText(Tab, 'Agendar'));
    await tocar(tester, find.byKey(Key('agendar-data-$data')));
    await tocar(tester, find.byKey(const Key('agendar-hora-09:00')));
    await digitar(tester, find.byKey(const Key('agendar-nome')), 'Carlos Silva');
    await digitar(tester, find.byKey(const Key('agendar-contato')), '(11) 98888-7777');
    await tocar(tester, find.byKey(const Key('agendar-confirmar')));
    expect(find.text('Horário marcado!'), findsOneWidget);
    final agendamentos = telemetria.eventosCom(Eventos.agendarHorario);
    expect(agendamentos, hasLength(1));
    expect(agendamentos.single.parametros['duracao_min'], 40);
    await encerrar(tester);
  });

  test('constantes de eventos são únicas e em snake_case', () {
    const nomes = [
      Eventos.login,
      Eventos.cadastro,
      Eventos.logout,
      Eventos.excluirConta,
      Eventos.criarAgente,
      Eventos.salvarAgente,
      Eventos.excluirAgente,
      Eventos.publicarAgente,
      Eventos.despublicarAgente,
      Eventos.salvarItemCatalogo,
      Eventos.mensagemTeste,
      Eventos.iniciarAssinatura,
      Eventos.cancelarAssinatura,
      Eventos.conectarMeta,
      Eventos.abrirCliente,
      Eventos.mensagemCliente,
      Eventos.agendarHorario,
      Eventos.deepLinkAberto,
      Eventos.notificacaoAberta,
      Eventos.erroApp,
    ];
    expect(nomes.toSet(), hasLength(nomes.length));
    for (final nome in nomes) {
      expect(nome, matches(RegExp(r'^[a-z][a-z0-9_]{0,39}$')));
    }
  });

  test('limparParametros descarta nulos, mantém num/String e converte o restante', () {
    final limpos = TelemetriaFirebase.limparParametros({
      'plano': 'anual',
      'duracao_min': 40,
      'desconto': 12.5,
      'nulo': null,
      'publicado': true,
      'itens': [1, 2],
      'vazio': '',
    });
    expect(limpos, {
      'plano': 'anual',
      'duracao_min': 40,
      'desconto': 12.5,
      'publicado': 'true',
      'itens': '[1, 2]',
      'vazio': '',
    });
    expect(limpos.containsKey('nulo'), isFalse);
  });

  test('Firebase sem chaves configuradas: opções nulas e telemetria é no-op seguro', () async {
    expect(opcoesFirebase(), isNull);
    expect(vapidKeyWeb(), '');
    expect(await inicializarFirebase(), isFalse);

    final telemetria = TelemetriaFirebase();
    await telemetria.iniciar();
    // Nada lança mesmo sem Firebase (os SDKs nunca são chamados).
    await telemetria.registrarEvento(Eventos.login, {'metodo': 'email'});
    await telemetria.definirTela('painel');
    await telemetria.definirUsuario('usuario-1');
    await telemetria.definirUsuario(null);
    await telemetria.registrarErro(StateError('falha'), StackTrace.current, contexto: 'teste', fatal: true);
    await telemetria.registrarErro(StateError('falha'), null);
  });

  test('configurarCapturaDeErros envia erros assíncronos à telemetria e preserva o handler anterior', () async {
    final telemetria = TelemetriaFake();
    final onErrorAnterior = PlatformDispatcher.instance.onError;
    final onErrorFlutterAnterior = FlutterError.onError;
    addTearDown(() {
      PlatformDispatcher.instance.onError = onErrorAnterior;
      FlutterError.onError = onErrorFlutterAnterior;
    });

    configurarCapturaDeErros(telemetria);
    expect(FlutterError.onError, isNot(same(onErrorFlutterAnterior)));

    final tratado = PlatformDispatcher.instance.onError!(ArgumentError('falha assíncrona'), StackTrace.current);
    expect(tratado, isTrue);
    expect(telemetria.erros, hasLength(1));
    expect(telemetria.erros.single.erro, isA<ArgumentError>());
    expect(telemetria.erros.single.contexto, 'assincrono');
    expect(telemetria.erros.single.fatal, isTrue);

    final tratado2 = PlatformDispatcher.instance.onError!(StateError('outra'), StackTrace.current);
    expect(tratado2, isTrue);
    expect(telemetria.erros, hasLength(2));
  });
}
