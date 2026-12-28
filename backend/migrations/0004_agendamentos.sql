-- Agenda do agente: horários marcados pelos clientes (widget do site / app do cliente).
-- item_id fica nulo se o item do catálogo for excluído depois; item_nome guarda o nome no momento do agendamento.
CREATE TABLE agendamentos (
    id uuid PRIMARY KEY,
    agente_id uuid NOT NULL REFERENCES agentes (id) ON DELETE CASCADE,
    item_id uuid REFERENCES catalogo_itens (id) ON DELETE SET NULL,
    item_nome text NOT NULL,
    cliente_nome text NOT NULL,
    cliente_contato text NOT NULL,
    data date NOT NULL,
    hora_inicio text NOT NULL,
    hora_fim text NOT NULL,
    status text NOT NULL DEFAULT 'confirmado' CHECK (status IN ('confirmado', 'cancelado', 'concluido')),
    observacao text NOT NULL DEFAULT '',
    criado_em timestamptz NOT NULL DEFAULT now(),
    atualizado_em timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX agendamentos_agente_data_idx ON agendamentos (agente_id, data);
-- Um horário confirmado por agente/data (evita marcação dupla em concorrência).
CREATE UNIQUE INDEX agendamentos_horario_unico ON agendamentos (agente_id, data, hora_inicio) WHERE status = 'confirmado';
