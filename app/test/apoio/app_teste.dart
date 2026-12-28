import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:theworldbusiness/core/armazenamento.dart';
import 'package:theworldbusiness/estado/providers.dart';
import 'package:theworldbusiness/main.dart';

import 'servidor_fake.dart';

/// Monta o app com o servidor falso e aguarda a primeira tela estabilizar.
Future<void> abrirApp(WidgetTester tester, ServidorFake servidor, Armazenamento armazenamento) async {
  await tester.pumpWidget(
    TheWorldBusinessApp(
      armazenamento: armazenamento,
      overrides: [httpClientProvider.overrideWithValue(servidor.cliente)],
    ),
  );
  await tester.pumpAndSettle();
}

/// Usa uma janela alta para caber os formulários longos sem rolagem na maioria dos testes.
void usarJanelaAlta(WidgetTester tester) {
  tester.view.physicalSize = const Size(1280, 3200);
  tester.view.devicePixelRatio = 1.0;
  addTearDown(tester.view.reset);
}

/// Toca em um widget, rolando até ele quando necessário.
Future<void> tocar(WidgetTester tester, Finder finder) async {
  await tester.ensureVisible(finder);
  await tester.pumpAndSettle();
  await tester.tap(finder);
  await tester.pumpAndSettle();
}

/// Digita em um campo, rolando até ele quando necessário.
Future<void> digitar(WidgetTester tester, Finder finder, String texto) async {
  await tester.ensureVisible(finder);
  await tester.pump();
  await tester.enterText(finder, texto);
  await tester.pump();
}

/// Deixa SnackBars e animações terminarem antes do fim do teste.
Future<void> encerrar(WidgetTester tester) async {
  await tester.pump(const Duration(seconds: 6));
  await tester.pumpAndSettle();
}

/// Verifica se algum SelectableText da tela contém o trecho informado.
bool contemSelecionavel(WidgetTester tester, String trecho) {
  return tester.widgetList<SelectableText>(find.byType(SelectableText)).any((widget) {
    return (widget.data ?? '').contains(trecho);
  });
}
