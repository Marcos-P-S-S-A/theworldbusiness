import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:theworldbusiness/core/armazenamento.dart';
import 'package:theworldbusiness/estado/providers.dart';
import 'package:theworldbusiness/main.dart';

import 'links_push_fakes.dart';
import 'servidor_fake.dart';
import 'telemetria_fake.dart';

/// Monta o app com o servidor falso, deep links, push e telemetria controlados pelo teste.
/// Devolve a telemetria fake usada (para conferir eventos e telas registrados).
Future<TelemetriaFake> abrirApp(
  WidgetTester tester,
  ServidorFake servidor,
  Armazenamento armazenamento, {
  FonteLinksFake? links,
  ServicoPushFake? push,
  TelemetriaFake? telemetria,
}) async {
  final fonteLinks = links ?? FonteLinksFake();
  final servicoPush = push ?? ServicoPushFake();
  final servicoTelemetria = telemetria ?? TelemetriaFake();
  await tester.pumpWidget(
    TheWorldBusinessApp(
      armazenamento: armazenamento,
      overrides: [
        httpClientProvider.overrideWithValue(servidor.cliente),
        fonteLinksProvider.overrideWithValue(fonteLinks),
        servicoPushProvider.overrideWithValue(servicoPush),
        telemetriaProvider.overrideWithValue(servicoTelemetria),
      ],
    ),
  );
  await tester.pumpAndSettle();
  return servicoTelemetria;
}

/// Usa uma janela alta para caber os formulários longos sem rolagem na maioria dos testes.
void usarJanelaAlta(WidgetTester tester) {
  tester.view.physicalSize = const Size(1280, 3200);
  tester.view.devicePixelRatio = 1.0;
  addTearDown(tester.view.reset);
}

/// Indica se o widget está construído e com o centro dentro da área visível da janela.
bool _visivelNaJanela(WidgetTester tester, Finder finder) {
  final elementos = finder.evaluate();
  if (elementos.isEmpty) return false;
  final objeto = elementos.first.renderObject;
  if (objeto is! RenderBox || !objeto.hasSize) return false;
  final centro = objeto.localToGlobal(objeto.size.center(Offset.zero));
  final tela = tester.view.physicalSize / tester.view.devicePixelRatio;
  return centro.dx >= 0 && centro.dy >= 0 && centro.dx <= tela.width && centro.dy <= tela.height;
}

/// Toca em um widget; só rola até ele quando está fora da área visível (evita
/// deslocar abas/PageViews quando o widget já está à vista).
Future<void> tocar(WidgetTester tester, Finder finder) async {
  if (!_visivelNaJanela(tester, finder)) {
    await tester.ensureVisible(finder);
    await tester.pumpAndSettle();
  }
  await tester.tap(finder);
  await tester.pumpAndSettle();
}

/// Digita em um campo; só rola até ele quando está fora da área visível.
Future<void> digitar(WidgetTester tester, Finder finder, String texto) async {
  if (!_visivelNaJanela(tester, finder)) {
    await tester.ensureVisible(finder);
    await tester.pump();
  }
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
