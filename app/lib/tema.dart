import 'package:material_ui/material_ui.dart';

const Color corMarca = Color(0xFF1A73E8);
const Color corFundo = Color(0xFF0B0F14);
const Color corCartao = Color(0xFF141B24);
const Color corSucesso = Color(0xFF22C55E);
const Color corAviso = Color(0xFFF59E0B);
const Color corPerigo = Color(0xFFEF4444);

/// Tema escuro do aplicativo (alinhado ao site e ao planejamento da marca).
ThemeData construirTema() {
  final esquema = ColorScheme.fromSeed(seedColor: corMarca, brightness: Brightness.dark);
  return ThemeData(
    brightness: Brightness.dark,
    colorScheme: esquema,
    scaffoldBackgroundColor: corFundo,
    visualDensity: VisualDensity.standard,
  );
}

/// Cor de destaque associada ao status do agente.
Color corStatusAgente(String status) {
  switch (status) {
    case 'publicado':
      return corSucesso;
    case 'suspenso':
      return corPerigo;
    default:
      return corAviso;
  }
}

/// Cor de destaque associada ao status da assinatura.
Color corStatusAssinatura(String status) {
  switch (status) {
    case 'ativa':
      return corSucesso;
    case 'expirada':
    case 'cancelada':
      return corPerigo;
    default:
      return corAviso;
  }
}
