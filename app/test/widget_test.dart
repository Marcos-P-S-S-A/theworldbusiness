import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:theworldbusiness/core/armazenamento.dart';

import 'apoio/app_teste.dart';
import 'apoio/servidor_fake.dart';

void main() {
  testWidgets('sem sessão, abre a tela de login com a marca', (tester) async {
    usarJanelaAlta(tester);
    final servidor = ServidorFake();
    final armazenamento = ArmazenamentoMemoria();

    await abrirApp(tester, servidor, armazenamento);

    expect(find.text('TheWorldBusiness'), findsOneWidget);
    expect(find.text('Entrar'), findsOneWidget);
    expect(find.byKey(const Key('login-email')), findsOneWidget);
    expect(find.byKey(const Key('login-senha')), findsOneWidget);
    await encerrar(tester);
  });
}
