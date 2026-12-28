import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:theworldbusiness/core/armazenamento.dart';
import 'package:theworldbusiness/core/erros.dart';
import 'package:theworldbusiness/core/telemetria.dart';
import 'package:theworldbusiness/estado/providers.dart';

import 'apoio/app_teste.dart';
import 'apoio/links_push_fakes.dart';
import 'apoio/servidor_fake.dart';

void main() {
  testWidgets('excluir conta: confirma a senha, apaga os dados no servidor, encerra a sessão e volta ao login', (tester) async {
    usarJanelaAlta(tester);
    final servidor = ServidorFake();
    final armazenamento = ArmazenamentoMemoria();
    await servidor.prepararSessaoComEmpresa(armazenamento, comAgente: true);
    final usuario = servidor.usuarios['ana@exemplo.com']!;
    final agenteId = servidor.agentes.values.single['id'] as String;
    servidor.criarItemTeste(agenteId: agenteId, nome: 'Corte masculino', precoCentavos: 4500, duracao: 40);
    servidor.publicarComAssinatura(agenteId);
    servidor.dispositivos.add({'token': 'token-aparelho-123', 'plataforma': 'android', 'usuario_id': usuario['id']});
    final push = ServicoPushFake();
    final telemetria = await abrirApp(tester, servidor, armazenamento, push: push);
    expect(find.text('Painel do empresário'), findsOneWidget);

    // Abre o diálogo e cancela: nada é apagado.
    await tocar(tester, find.byKey(const Key('painel-excluir-conta')));
    expect(find.byType(AlertDialog), findsOneWidget);
    expect(find.textContaining('Esta ação é permanente.'), findsOneWidget);
    await tocar(tester, find.byKey(const Key('excluir-conta-cancelar')));
    expect(find.text('Painel do empresário'), findsOneWidget);
    expect(servidor.usuarios, hasLength(1));
    expect(servidor.chamadas.where((c) => c == 'DELETE /v1/me'), isEmpty);

    // Sem senha: validação local, sem chamar o servidor.
    await tocar(tester, find.byKey(const Key('painel-excluir-conta')));
    await tocar(tester, find.byKey(const Key('excluir-conta-confirmar')));
    expect(find.text('Informe sua senha para confirmar a exclusão.'), findsOneWidget);
    expect(servidor.chamadas.where((c) => c == 'DELETE /v1/me'), isEmpty);
    expect(servidor.usuarios, hasLength(1));

    // Senha errada: erro do servidor no campo, sessão e dados continuam intactos.
    await digitar(tester, find.byKey(const Key('excluir-conta-senha')), 'senha-errada');
    await tocar(tester, find.byKey(const Key('excluir-conta-confirmar')));
    expect(find.text('Senha incorreta.'), findsOneWidget);
    expect(find.byType(AlertDialog), findsOneWidget);
    expect(servidor.usuarios, hasLength(1));
    expect(servidor.agentes, hasLength(1));
    expect(servidor.dispositivos, hasLength(1));
    expect(await armazenamento.ler('access_token'), isNotNull);
    expect(telemetria.eventosCom(Eventos.excluirConta), isEmpty);

    // Senha correta: conta e dados apagados, tokens limpos e de volta ao login.
    await digitar(tester, find.byKey(const Key('excluir-conta-senha')), 'senha-forte-1');
    await tocar(tester, find.byKey(const Key('excluir-conta-confirmar')));
    expect(find.text('Entrar'), findsOneWidget);
    expect(find.text('Conta excluída.'), findsOneWidget);
    expect(servidor.chamadas.where((c) => c == 'DELETE /v1/me').length, 2); // tentativa com senha errada + exclusão
    expect(servidor.usuarios, isEmpty);
    expect(servidor.empresas, isEmpty);
    expect(servidor.agentes, isEmpty);
    expect(servidor.itens, isEmpty);
    expect(servidor.canais, isEmpty);
    expect(servidor.assinaturas, isEmpty);
    expect(servidor.pagamentos, isEmpty);
    expect(servidor.agendamentos, isEmpty);
    expect(servidor.dispositivos, isEmpty);
    expect(await armazenamento.ler('access_token'), isNull);
    expect(await armazenamento.ler('refresh_token'), isNull);
    expect(servidor.usuarioAtualId, isNull);

    // Telemetria: evento da exclusão e usuário desvinculado.
    expect(telemetria.eventosCom(Eventos.excluirConta), hasLength(1));
    expect(telemetria.usuarios.last, isNull);
    // O e-mail fica livre para um novo cadastro.
    expect(find.byKey(const Key('login-ir-registro')), findsOneWidget);
    await encerrar(tester);
  });

  test('API: excluirConta envia a senha, limpa os tokens e propaga senha inválida', () async {
    final servidor = ServidorFake();
    final armazenamento = ArmazenamentoMemoria();
    await servidor.prepararSessaoComEmpresa(armazenamento, comAgente: true);
    final usuario = servidor.usuarios['ana@exemplo.com']!;
    final opcoes = ProviderContainer(
      overrides: [
        armazenamentoProvider.overrideWithValue(armazenamento),
        httpClientProvider.overrideWithValue(servidor.cliente),
      ],
    );
    addTearDown(opcoes.dispose);
    final api = opcoes.read(apiProvider);
    // Carrega os tokens salvos pela preparação da sessão.
    expect((await api.restaurarSessao())?.id, usuario['id']);

    await expectLater(
      api.excluirConta('senha-errada'),
      throwsA(isA<ApiException>().having((e) => e.codigo, 'codigo', 'senha_invalida')),
    );
    expect(await armazenamento.ler('access_token'), isNotNull);

    await api.excluirConta('senha-forte-1');
    expect(servidor.usuarios.values.where((u) => u['id'] == usuario['id']), isEmpty);
    expect(await armazenamento.ler('access_token'), isNull);
    expect(await armazenamento.ler('refresh_token'), isNull);
    expect(api.usuarioAtual, isNull);
    expect(servidor.chamadas.where((c) => c == 'DELETE /v1/me').length, 2);
  });
}
