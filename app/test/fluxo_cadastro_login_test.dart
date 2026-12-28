import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:theworldbusiness/core/armazenamento.dart';

import 'apoio/app_teste.dart';
import 'apoio/servidor_fake.dart';

void main() {
  testWidgets('cadastro leva ao onboarding da empresa e ao painel; logout volta ao login', (tester) async {
    usarJanelaAlta(tester);
    final servidor = ServidorFake();
    final armazenamento = ArmazenamentoMemoria();
    await abrirApp(tester, servidor, armazenamento);

    expect(find.text('Entrar'), findsOneWidget);
    await tocar(tester, find.byKey(const Key('login-ir-registro')));
    expect(find.text('Criar conta'), findsWidgets);

    // Validação local impede o envio com campos vazios.
    await tocar(tester, find.byKey(const Key('registro-criar')));
    expect(find.text('Informe seu nome.'), findsOneWidget);
    expect(find.text('Informe seu e-mail.'), findsOneWidget);
    expect(find.text('Informe uma senha.'), findsOneWidget);

    // Senhas diferentes e senha curta são barradas no formulário.
    await digitar(tester, find.byKey(const Key('registro-nome')), 'Ana Souza');
    await digitar(tester, find.byKey(const Key('registro-email')), 'Ana@Exemplo.com');
    await digitar(tester, find.byKey(const Key('registro-senha')), 'curta');
    await digitar(tester, find.byKey(const Key('registro-confirmar')), 'curta');
    await tocar(tester, find.byKey(const Key('registro-criar')));
    expect(find.text('Use pelo menos 8 caracteres.'), findsOneWidget);

    await digitar(tester, find.byKey(const Key('registro-senha')), 'senha-forte-1');
    await digitar(tester, find.byKey(const Key('registro-confirmar')), 'senha-forte-2');
    await tocar(tester, find.byKey(const Key('registro-criar')));
    expect(find.text('As senhas não conferem.'), findsOneWidget);

    await digitar(tester, find.byKey(const Key('registro-confirmar')), 'senha-forte-1');
    await tocar(tester, find.byKey(const Key('registro-criar')));

    // Sem empresa, o app cai no onboarding "Cadastre sua empresa".
    expect(find.text('Cadastre sua empresa'), findsOneWidget);
    expect(servidor.usuarios['ana@exemplo.com']?['nome'], 'Ana Souza');
    expect(servidor.accessToken, isNotNull);

    // Validação da empresa: nome, CNAE e UF são obrigatórios.
    await digitar(tester, find.byKey(const Key('empresa-nome')), '  Barbearia da Ana ');
    await digitar(tester, find.byKey(const Key('empresa-cnae')), '9602-5/01');
    await tocar(tester, find.byKey(const Key('empresa-salvar')));
    expect(find.text('Selecione a UF.'), findsOneWidget);
    expect(servidor.empresas, isEmpty);

    await tester.tap(find.byKey(const Key('empresa-uf')));
    await tester.pumpAndSettle();
    await tester.tap(find.text('SP').last);
    await tester.pumpAndSettle();
    await digitar(tester, find.byKey(const Key('empresa-municipios')), 'São Paulo, Campinas, São Paulo');
    await tocar(tester, find.byKey(const Key('empresa-salvar')));

    expect(find.text('Painel do empresário'), findsOneWidget);
    expect(find.text('Barbearia da Ana'), findsWidgets);
    expect(find.text('Você ainda não tem agentes.'), findsOneWidget);
    final empresa = servidor.empresas.values.single;
    expect(empresa['nome'], 'Barbearia da Ana');
    expect(empresa['estado'], 'SP');
    expect(empresa['municipios'], ['São Paulo', 'Campinas']);

    // Logout com confirmação volta para o login e limpa os tokens.
    await tocar(tester, find.byKey(const Key('painel-sair')));
    await tester.tap(find.widgetWithText(FilledButton, 'Sair'));
    await tester.pumpAndSettle();
    expect(find.text('Entrar'), findsOneWidget);
    expect(await armazenamento.ler('access_token'), isNull);
    expect(await armazenamento.ler('refresh_token'), isNull);
    await encerrar(tester);
  });

  testWidgets('login inválido mostra erro da API e login válido abre o painel', (tester) async {
    usarJanelaAlta(tester);
    final servidor = ServidorFake();
    final armazenamento = ArmazenamentoMemoria();
    await servidor.prepararSessaoComEmpresa(armazenamento, comAgente: true);
    // Remove os tokens para iniciar na tela de login (o usuário continua cadastrado no servidor).
    await armazenamento.remover('access_token');
    await armazenamento.remover('refresh_token');
    await abrirApp(tester, servidor, armazenamento);

    expect(find.text('Entrar'), findsOneWidget);
    await digitar(tester, find.byKey(const Key('login-email')), 'ana@exemplo.com');
    await digitar(tester, find.byKey(const Key('login-senha')), 'senha-errada');
    await tocar(tester, find.byKey(const Key('login-entrar')));
    expect(find.text('E-mail ou senha inválidos.'), findsOneWidget);
    expect(find.text('Painel do empresário'), findsNothing);

    await digitar(tester, find.byKey(const Key('login-senha')), 'senha-forte-1');
    await tocar(tester, find.byKey(const Key('login-entrar')));
    expect(find.text('Painel do empresário'), findsOneWidget);
    expect(find.text('Bia'), findsOneWidget);
    expect(servidor.chamadas, contains('GET /v1/agentes'));
    await encerrar(tester);
  });

  testWidgets('sessão persistida é restaurada ao abrir o app', (tester) async {
    usarJanelaAlta(tester);
    final servidor = ServidorFake();
    final armazenamento = ArmazenamentoMemoria();
    await servidor.prepararSessaoComEmpresa(armazenamento, comAgente: true);

    await abrirApp(tester, servidor, armazenamento);

    expect(find.text('Painel do empresário'), findsOneWidget);
    expect(servidor.chamadas, contains('GET /v1/me'));
    expect(servidor.chamadas, contains('GET /v1/empresa'));
    await encerrar(tester);
  });
}
