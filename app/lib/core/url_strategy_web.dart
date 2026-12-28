import 'package:flutter_web_plugins/url_strategy.dart';

/// Usa URLs "limpas" no Flutter web (`https://app.../cliente/<chave>` em vez de `/#/cliente/<chave>`).
void configurarUrlWeb() {
  usePathUrlStrategy();
}
