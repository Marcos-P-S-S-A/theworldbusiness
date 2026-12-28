import 'package:material_ui/material_ui.dart';

import '../../core/modelos.dart';
import '../../core/rotulos.dart';
import '../comuns.dart';

String _duasCasas(int valor) => valor.toString().padLeft(2, '0');

String _formatarHora(TimeOfDay hora) => '${_duasCasas(hora.hour)}:${_duasCasas(hora.minute)}';

Future<String?> escolherHora(BuildContext context, String atual, String ajuda) async {
  var inicial = const TimeOfDay(hour: 9, minute: 0);
  final partes = atual.split(':');
  if (partes.length == 2) {
    final hora = int.tryParse(partes[0]);
    final minuto = int.tryParse(partes[1]);
    if (hora != null && minuto != null) inicial = TimeOfDay(hour: hora, minute: minuto);
  }
  final escolhida = await showTimePicker(
    context: context,
    initialTime: inicial,
    helpText: ajuda,
    cancelText: 'Cancelar',
    confirmText: 'Ok',
    builder: (contexto, filho) => MediaQuery(
      data: MediaQuery.of(contexto).copyWith(alwaysUse24HourFormat: true),
      child: filho ?? const SizedBox.shrink(),
    ),
  );
  return escolhida == null ? null : _formatarHora(escolhida);
}

/// Passo 3 do wizard: Atendimento (agendamentos, modalidades, agenda e horários).
class PassoAtendimento extends StatelessWidget {
  const PassoAtendimento({super.key, required this.regras, required this.onChanged});

  final Regras regras;
  final ValueChanged<Regras> onChanged;

  void _alternarModalidade(String modalidade, bool marcado) {
    final lista = [...regras.modalidades];
    if (marcado) {
      if (!lista.contains(modalidade)) lista.add(modalidade);
    } else {
      lista.remove(modalidade);
    }
    onChanged(regras.copyWith(modalidades: lista));
  }

  void _alternarDia(int dia, bool marcado) {
    final dias = [...regras.diasFuncionamento];
    final horarios = {...regras.horariosPorDia};
    if (marcado) {
      if (!dias.contains(dia)) dias.add(dia);
      dias.sort();
      horarios.putIfAbsent(
        '$dia',
        () => const HorarioDia(abertura: '09:00', fechamento: '18:00', intervaloInicio: '12:00', intervaloFim: '13:00'),
      );
    } else {
      dias.remove(dia);
      horarios.remove('$dia');
    }
    onChanged(regras.copyWith(diasFuncionamento: dias, horariosPorDia: horarios));
  }

  void _atualizarHorario(int dia, HorarioDia horario) {
    onChanged(regras.copyWith(horariosPorDia: {...regras.horariosPorDia, '$dia': horario}));
  }

  @override
  Widget build(BuildContext context) {
    final tema = Theme.of(context);
    final diasSelecionados = [...regras.diasFuncionamento]..sort();
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        const TituloSecao('Atendimento', subtitulo: 'Como o agente atende e quando pode agendar.'),
        CartaoApp(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              SwitchListTile(
                contentPadding: EdgeInsets.zero,
                title: const Text('Realiza agendamentos'),
                subtitle: const Text('O agente pode marcar serviços com data e horário.'),
                value: regras.realizaAgendamentos,
                onChanged: (marcado) {
                  if (!marcado) {
                    onChanged(regras.copyWith(
                      realizaAgendamentos: false,
                      modalidades: const [],
                      gerenciaAgenda: false,
                      diasFuncionamento: const [],
                      horariosPorDia: const {},
                    ));
                  } else {
                    onChanged(regras.copyWith(realizaAgendamentos: true));
                  }
                },
              ),
              if (regras.realizaAgendamentos) ...[
                const SizedBox(height: 8),
                Text('Modalidades de atendimento', style: tema.textTheme.labelLarge),
                const SizedBox(height: 8),
                Wrap(
                  spacing: 8,
                  runSpacing: 8,
                  children: rotulosModalidades.entries.map((entrada) {
                    return FilterChip(
                      label: Text(entrada.value),
                      selected: regras.modalidades.contains(entrada.key),
                      onSelected: (marcado) => _alternarModalidade(entrada.key, marcado),
                    );
                  }).toList(),
                ),
                const Divider(height: 28),
                SwitchListTile(
                  contentPadding: EdgeInsets.zero,
                  title: const Text('Gerencia agenda'),
                  subtitle: const Text('Define dias de funcionamento e horários por dia.'),
                  value: regras.gerenciaAgenda,
                  onChanged: (marcado) {
                    if (!marcado) {
                      onChanged(regras.copyWith(
                        gerenciaAgenda: false,
                        diasFuncionamento: const [],
                        horariosPorDia: const {},
                      ));
                    } else {
                      onChanged(regras.copyWith(gerenciaAgenda: true));
                    }
                  },
                ),
                if (regras.gerenciaAgenda) ...[
                  const SizedBox(height: 4),
                  Text('Dias de funcionamento', style: tema.textTheme.labelLarge),
                  const SizedBox(height: 8),
                  Wrap(
                    spacing: 8,
                    runSpacing: 8,
                    children: List.generate(7, (dia) {
                      return FilterChip(
                        label: Text(rotulosDiasCurtos[dia] ?? '$dia'),
                        selected: regras.diasFuncionamento.contains(dia),
                        onSelected: (marcado) => _alternarDia(dia, marcado),
                      );
                    }),
                  ),
                  if (diasSelecionados.isEmpty) ...[
                    const SizedBox(height: 12),
                    const Text('Selecione ao menos um dia para informar os horários.', style: TextStyle(color: Colors.white70)),
                  ],
                  for (final dia in diasSelecionados) ...[
                    const SizedBox(height: 12),
                    _CartaoHorarioDia(
                      dia: dia,
                      horario: regras.horariosPorDia['$dia'] ?? const HorarioDia(abertura: '09:00', fechamento: '18:00'),
                      onChanged: (horario) => _atualizarHorario(dia, horario),
                    ),
                  ],
                ],
              ],
            ],
          ),
        ),
      ],
    );
  }
}

class _CartaoHorarioDia extends StatelessWidget {
  const _CartaoHorarioDia({required this.dia, required this.horario, required this.onChanged});

  final int dia;
  final HorarioDia horario;
  final ValueChanged<HorarioDia> onChanged;

  Future<void> _escolher(BuildContext context, String campo) async {
    final rotulos = {
      'abertura': 'Abertura',
      'fechamento': 'Fechamento',
      'intervaloInicio': 'Início do intervalo',
      'intervaloFim': 'Fim do intervalo',
    };
    final atual = switch (campo) {
      'abertura' => horario.abertura,
      'fechamento' => horario.fechamento,
      'intervaloInicio' => horario.intervaloInicio,
      _ => horario.intervaloFim,
    };
    final nova = await escolherHora(context, atual.isEmpty ? '09:00' : atual, rotulos[campo] ?? 'Horário');
    if (nova == null) return;
    switch (campo) {
      case 'abertura':
        onChanged(horario.copyWith(abertura: nova));
      case 'fechamento':
        onChanged(horario.copyWith(fechamento: nova));
      case 'intervaloInicio':
        onChanged(horario.copyWith(intervaloInicio: nova));
      case 'intervaloFim':
        onChanged(horario.copyWith(intervaloFim: nova));
    }
  }

  @override
  Widget build(BuildContext context) {
    final temIntervalo = horario.intervaloInicio.isNotEmpty && horario.intervaloFim.isNotEmpty;
    return Container(
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: Colors.white.withValues(alpha: 0.04),
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: Colors.white10),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(rotulosDias[dia] ?? 'Dia $dia', style: const TextStyle(fontWeight: FontWeight.w600)),
          const SizedBox(height: 8),
          Wrap(
            spacing: 8,
            runSpacing: 8,
            crossAxisAlignment: WrapCrossAlignment.center,
            children: [
              OutlinedButton(
                onPressed: () => _escolher(context, 'abertura'),
                child: Text('Abre ${horario.abertura}'),
              ),
              OutlinedButton(
                onPressed: () => _escolher(context, 'fechamento'),
                child: Text('Fecha ${horario.fechamento}'),
              ),
              if (temIntervalo) ...[
                OutlinedButton(
                  onPressed: () => _escolher(context, 'intervaloInicio'),
                  child: Text('Intervalo ${horario.intervaloInicio}–${horario.intervaloFim}'),
                ),
                IconButton(
                  tooltip: 'Remover intervalo',
                  icon: const Icon(Icons.close, size: 18),
                  onPressed: () => onChanged(horario.copyWith(intervaloInicio: '', intervaloFim: '')),
                ),
              ] else
                TextButton.icon(
                  onPressed: () => onChanged(horario.copyWith(intervaloInicio: '12:00', intervaloFim: '13:00')),
                  icon: const Icon(Icons.add, size: 16),
                  label: const Text('Adicionar intervalo'),
                ),
            ],
          ),
        ],
      ),
    );
  }
}

/// Passo 4 do wizard: Vendas (produtos e tipos).
class PassoVendas extends StatelessWidget {
  const PassoVendas({super.key, required this.regras, required this.onChanged});

  final Regras regras;
  final ValueChanged<Regras> onChanged;

  void _alternarTipo(String tipo, bool marcado) {
    final lista = [...regras.tiposProduto];
    if (marcado) {
      if (!lista.contains(tipo)) lista.add(tipo);
    } else {
      lista.remove(tipo);
    }
    onChanged(regras.copyWith(tiposProduto: lista));
  }

  @override
  Widget build(BuildContext context) {
    final tema = Theme.of(context);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        const TituloSecao('Vendas', subtitulo: 'O que o agente pode vender além dos serviços.'),
        CartaoApp(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              SwitchListTile(
                contentPadding: EdgeInsets.zero,
                title: const Text('Vende produtos'),
                subtitle: const Text('Habilita a venda de produtos físicos, virtuais ou imóveis.'),
                value: regras.vendeProdutos,
                onChanged: (marcado) {
                  if (!marcado) {
                    onChanged(regras.copyWith(vendeProdutos: false, tiposProduto: const []));
                  } else {
                    onChanged(regras.copyWith(vendeProdutos: true));
                  }
                },
              ),
              if (regras.vendeProdutos) ...[
                const SizedBox(height: 8),
                Text('Tipos de produto', style: tema.textTheme.labelLarge),
                const SizedBox(height: 8),
                Wrap(
                  spacing: 8,
                  runSpacing: 8,
                  children: rotulosTiposProduto.entries.map((entrada) {
                    return FilterChip(
                      label: Text(entrada.value),
                      selected: regras.tiposProduto.contains(entrada.key),
                      onSelected: (marcado) => _alternarTipo(entrada.key, marcado),
                    );
                  }).toList(),
                ),
              ],
            ],
          ),
        ),
      ],
    );
  }
}
