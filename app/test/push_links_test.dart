import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:theworldbusiness/core/armazenamento.dart';
import 'package:theworldbusiness/core/links_profundos.dart';
import 'package:theworldbusiness/core/push.dart';
import 'package:theworldbusiness/core/telemetria.dart';

import 'apoio/app_teste.dart';
import 'apoio/links_push_fakes.dart';
import 'apoio/servidor_fake.dart';

Future<({ServidorFake servidor, ArmazenamentoMemoria armazenamento, String agenteId, String chave, Map<String, dynamic> usuario})> prepararClientePublicado() async {
  final servidor = ServidorFake();
  final armazenamento = ArmazenamentoMemoria();
  final usuario = await servidor.prepararSessaoComEmpresa(armazenamento, comAgente: true);
  // O app abre deslogado (o cliente não faz login).
  await armazenamento.remover('access_token');
  await armazenamento.remover('refresh_token');
  final agenteId = servidor.agentes.values.single['id'] as String;
  servidor.criarItemTeste(agenteId: agenteId, nome: 'Corte masculino', precoCentavos: 4500, duracao: 40);
  servidor.criarItemTeste(agenteId: agenteId, nome: 'Camiseta', tipo: 'produto_fisico', precoCentavos: 5990);
  servidor.publicarComAssinatura(agenteId);
  return (servidor: servidor, armazenamento: armazenamento, agenteId: agenteId, chave: servidor.chaveWidgetDoAgente(agenteId), usuario: usuario);
}

void main() {
  group('deep links', () {
    testWidgets('links com o app aberto: convite abre o cliente; domínio desconhecido é ignorado; painel sem login cai no login', (tester) async {
      usarJanelaAlta(tester);
      final cenario = await prepararClientePublicado();
      final links = FonteLinksFake();
      final telemetria = await abrirApp(tester, cenario.servidor, cenario.armazenamento, links: links);
      expect(find.text('Entrar'), findsOneWidget);

      // Esquema próprio: theworldbusiness://cliente/<chave>.
      links.abrir(Uri.parse('theworldbusiness://cliente/${cenario.chave}'));
      await tester.pumpAndSettle();
      expect(find.text('Bia'), findsOneWidget);
      expect(find.text('Barbearia da Ana'), findsOneWidget);
      expect(find.text('Corte masculino'), findsOneWidget);
      expect(find.text('Entrar'), findsNothing);
      expect(telemetria.eventosCom(Eventos.deepLinkAberto).map((e) => e.parametros['rota']), ['/cliente/${cenario.chave}']);

      // Alias https /convite/<chave> do domínio do app.
      links.abrir(Uri.parse('https://app.theworldbusiness.com.br/convite/${cenario.chave}'));
      await tester.pumpAndSettle();
      expect(find.text('Corte masculino'), findsOneWidget);
      expect(telemetria.eventosCom(Eventos.deepLinkAberto), hasLength(2));

      // Link de outro domínio não é tratado pelo app (nem gera evento).
      links.abrir(Uri.parse('https://site-qualquer.com.br/cliente/${cenario.chave}'));
      await tester.pumpAndSettle();
      expect(find.text('Corte masculino'), findsOneWidget);
      expect(telemetria.eventosCom(Eventos.deepLinkAberto), hasLength(2));

      // Link para o painel sem sessão: o painel redireciona para o login.
      links.abrir(Uri.parse('theworldbusiness://painel'));
      await tester.pumpAndSettle();
      expect(find.text('Entrar'), findsOneWidget);
      expect(telemetria.eventosCom(Eventos.deepLinkAberto).last.parametros['rota'], '/painel');
      await encerrar(tester);
    });

    testWidgets('link inicial do app abre direto o atendimento do cliente (sem passar pelo login)', (tester) async {
      usarJanelaAlta(tester);
      final cenario = await prepararClientePublicado();
      final links = FonteLinksFake(inicial: Uri.parse('theworldbusiness://cliente/${cenario.chave}'));
      await abrirApp(tester, cenario.servidor, cenario.armazenamento, links: links);

      expect(find.text('Entrar'), findsNothing);
      expect(find.text('Bia'), findsOneWidget);
      expect(find.text('Corte masculino'), findsOneWidget);
      expect(find.widgetWithText(Tab, 'Agendar'), findsOneWidget);
      await encerrar(tester);
    });

    testWidgets('link inicial de agente do empresário abre o wizard', (tester) async {
      usarJanelaAlta(tester);
      final servidor = ServidorFake();
      final armazenamento = ArmazenamentoMemoria();
      final usuario = await servidor.prepararSessaoComEmpresa(armazenamento, comAgente: true);
      final agenteId = servidor.agentes.values.single['id'] as String;
      final links = FonteLinksFake(inicial: Uri.parse('theworldbusiness://agentes/$agenteId/wizard'));
      await abrirApp(tester, servidor, armazenamento, links: links);

      expect(find.text('Passo 1 de 9 · Negócio'), findsOneWidget);
      expect(find.text('Seu negócio'), findsOneWidget);
      expect(servidor.usuarioAtualId, usuario['id']);
      await encerrar(tester);
    });

    test('rotaDeLink e rotaParaNavegacao', () {
      final chave = 'a' * 64;
      expect(rotaDeLink(Uri.parse('theworldbusiness://cliente/$chave')), '/cliente/$chave');
      expect(rotaDeLink(Uri.parse('theworldbusiness:///convite/$chave')), '/cliente/$chave');
      expect(rotaDeLink(Uri.parse('https://app.theworldbusiness.com.br/cliente/$chave?utm=1')), '/cliente/$chave');
      expect(rotaDeLink(Uri.parse('https://www.theworldbusiness.com.br/convite/$chave')), '/cliente/$chave');
      expect(rotaDeLink(Uri.parse('http://localhost:8080/cliente/$chave')), '/cliente/$chave');
      expect(rotaDeLink(Uri.parse('theworldbusiness://cliente')), '/cliente');
      expect(rotaDeLink(Uri.parse('theworldbusiness://cliente/curto')), '/cliente');
      expect(rotaDeLink(Uri.parse('theworldbusiness://agentes/ag-1/wizard')), '/agentes/ag-1/wizard');
      expect(rotaDeLink(Uri.parse('theworldbusiness://agentes/ag-1')), '/painel');
      expect(rotaDeLink(Uri.parse('theworldbusiness://painel')), '/painel');
      expect(rotaDeLink(Uri.parse('theworldbusiness://empresa')), '/empresa');
      expect(rotaDeLink(Uri.parse('https://site-estranho.com.br/cliente/$chave')), isNull);
      expect(rotaDeLink(Uri.parse('mailto:contato@exemplo.com')), isNull);
      expect(rotaDeLink(Uri.parse('theworldbusiness://desconhecido')), isNull);
      expect(rotaDeLink(Uri.parse('https://app.theworldbusiness.com.br/')), isNull);

      expect(rotaParaNavegacao('/cliente/$chave'), '/cliente/$chave');
      expect(rotaParaNavegacao('theworldbusiness://convite/$chave'), '/cliente/$chave');
      expect(rotaParaNavegacao('https://app.theworldbusiness.com.br/painel'), '/painel');
      expect(rotaParaNavegacao(''), isNull);
      expect(rotaParaNavegacao(null), isNull);
      expect(rotaParaNavegacao('texto qualquer'), isNull);
    });
  });

  group('notificações push', () {
    testWidgets('token do aparelho é registrado após o login; mensagem em primeiro plano vira aviso; toque navega para a rota', (tester) async {
      usarJanelaAlta(tester);
      final cenario = await prepararClientePublicado();
      final push = ServicoPushFake();
      final telemetria = await abrirApp(tester, cenario.servidor, cenario.armazenamento, push: push);
      expect(push.iniciado, isTrue);
      expect(telemetria.iniciado, isTrue);
      expect(find.text('Entrar'), findsOneWidget);

      // Token chega antes do login: não pode ser registrado (rota autenticada).
      push.emitirToken('token-aparelho-teste-123');
      await tester.pumpAndSettle();
      expect(cenario.servidor.dispositivos, isEmpty);

      // Login: o token pendente é registrado para o usuário autenticado.
      await digitar(tester, find.byKey(const Key('login-email')), 'ana@exemplo.com');
      await digitar(tester, find.byKey(const Key('login-senha')), 'senha-forte-1');
      await tocar(tester, find.byKey(const Key('login-entrar')));
      expect(find.text('Painel do empresário'), findsOneWidget);
      expect(cenario.servidor.dispositivos, hasLength(1));
      expect(cenario.servidor.dispositivos.single['token'], 'token-aparelho-teste-123');
      expect(cenario.servidor.dispositivos.single['usuario_id'], cenario.usuario['id']);
      expect(cenario.servidor.dispositivos.single['plataforma'], plataformaAtual());
      expect(cenario.servidor.chamadas.where((c) => c == 'POST /v1/dispositivos').length, 1);

      // Emitir o mesmo token de novo não duplica o registro.
      push.emitirToken('token-aparelho-teste-123');
      await tester.pumpAndSettle();
      expect(cenario.servidor.dispositivos, hasLength(1));
      expect(cenario.servidor.chamadas.where((c) => c == 'POST /v1/dispositivos').length, 1);

      // Notificação em primeiro plano: aviso na tela.
      push.receber(const MensagemPush(titulo: 'Novo agendamento', corpo: 'Corte masculino — 04/01 às 09:00'));
      await tester.pumpAndSettle();
      expect(find.textContaining('Novo agendamento'), findsOneWidget);
      expect(find.textContaining('Corte masculino — 04/01 às 09:00'), findsOneWidget);
      await tester.pump(const Duration(seconds: 5));
      await tester.pumpAndSettle();

      // Toque na notificação: navega para a rota indicada (tela do cliente do convite).
      push.abrirNotificacao(MensagemPush(titulo: 'Convite', corpo: 'Fale com a gente', rota: '/cliente/${cenario.chave}'));
      await tester.pumpAndSettle();
      expect(find.text('Bia'), findsOneWidget);
      expect(find.text('Corte masculino'), findsOneWidget);
      final abertas = telemetria.eventosCom(Eventos.notificacaoAberta);
      expect(abertas, hasLength(1));
      expect(abertas.single.parametros['rota'], '/cliente/${cenario.chave}');
      expect(telemetria.telas, contains('cliente'));

      // Notificação sem rota (ou com rota desconhecida) não muda de tela nem gera evento.
      push.abrirNotificacao(const MensagemPush(titulo: 'Só aviso', corpo: 'Sem rota'));
      await tester.pumpAndSettle();
      expect(find.text('Corte masculino'), findsOneWidget);
      expect(telemetria.eventosCom(Eventos.notificacaoAberta), hasLength(1));
      await encerrar(tester);
    });

    testWidgets('mensagem de push recebida sem texto não exibe aviso', (tester) async {
      usarJanelaAlta(tester);
      final servidor = ServidorFake();
      final armazenamento = ArmazenamentoMemoria();
      await servidor.prepararSessaoComEmpresa(armazenamento, comAgente: true);
      final push = ServicoPushFake();
      await abrirApp(tester, servidor, armazenamento, push: push);
      expect(find.text('Painel do empresário'), findsOneWidget);

      push.receber(const MensagemPush());
      await tester.pumpAndSettle();
      expect(find.byType(SnackBar), findsNothing);

      push.receber(const MensagemPush(titulo: 'Só título'));
      await tester.pumpAndSettle();
      expect(find.text('Só título'), findsOneWidget);
      await encerrar(tester);
    });

    test('MensagemPush.texto e plataformaAtual', () {
      expect(const MensagemPush(titulo: 'T', corpo: 'C').texto, 'T\nC');
      expect(const MensagemPush(titulo: 'T').texto, 'T');
      expect(const MensagemPush(corpo: 'C').texto, 'C');
      expect(const MensagemPush().texto, '');
      expect(['android', 'ios', 'web'], contains(plataformaAtual()));
    });
  });
}
