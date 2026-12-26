import 'package:flutter_test/flutter_test.dart';

import 'package:theworldbusiness/main.dart';

void main() {
  testWidgets('exibe o nome do produto na tela inicial', (
    WidgetTester tester,
  ) async {
    await tester.pumpWidget(const TheWorldBusinessApp());

    expect(find.text('TheWorldBusiness'), findsOneWidget);
  });
}
