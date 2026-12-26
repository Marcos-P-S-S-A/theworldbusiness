-- Esquema inicial do TheWorldBusiness (PostgreSQL 16).

CREATE TABLE usuarios (
    id uuid PRIMARY KEY,
    email text NOT NULL UNIQUE,
    senha_hash text NOT NULL,
    nome text NOT NULL,
    papel text NOT NULL DEFAULT 'empresario' CHECK (papel IN ('empresario', 'admin')),
    criado_em timestamptz NOT NULL DEFAULT now(),
    atualizado_em timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE auth_refresh_tokens (
    id uuid PRIMARY KEY,
    usuario_id uuid NOT NULL REFERENCES usuarios (id) ON DELETE CASCADE,
    token_hash text NOT NULL UNIQUE,
    expira_em timestamptz NOT NULL,
    revogado_em timestamptz,
    criado_em timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX auth_refresh_tokens_usuario_idx ON auth_refresh_tokens (usuario_id);

CREATE TABLE empresas (
    id uuid PRIMARY KEY,
    usuario_id uuid NOT NULL UNIQUE REFERENCES usuarios (id) ON DELETE CASCADE,
    nome text NOT NULL,
    segmento_cnae text NOT NULL DEFAULT '',
    estado text NOT NULL DEFAULT '',
    municipios text[] NOT NULL DEFAULT '{}',
    criado_em timestamptz NOT NULL DEFAULT now(),
    atualizado_em timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE agentes (
    id uuid PRIMARY KEY,
    empresa_id uuid NOT NULL REFERENCES empresas (id) ON DELETE CASCADE,
    nome text NOT NULL,
    apresentacao text NOT NULL DEFAULT '',
    manual_pdf bytea,
    manual_pdf_nome text NOT NULL DEFAULT '',
    nome_responsavel text NOT NULL DEFAULT '',
    whatsapp_responsavel text NOT NULL DEFAULT '',
    whatsapp_transferencia text NOT NULL DEFAULT '',
    status text NOT NULL DEFAULT 'rascunho' CHECK (status IN ('rascunho', 'publicado', 'suspenso')),
    criado_em timestamptz NOT NULL DEFAULT now(),
    atualizado_em timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX agentes_empresa_idx ON agentes (empresa_id);

-- Regras do wizard (passos 3, 4 e 6): atendimento, vendas e instruções.
CREATE TABLE agente_regras (
    id uuid PRIMARY KEY,
    agente_id uuid NOT NULL UNIQUE REFERENCES agentes (id) ON DELETE CASCADE,
    realiza_agendamentos boolean NOT NULL DEFAULT false,
    modalidades text[] NOT NULL DEFAULT '{}',
    gerencia_agenda boolean NOT NULL DEFAULT false,
    dias_funcionamento integer[] NOT NULL DEFAULT '{}',
    horarios_por_dia jsonb NOT NULL DEFAULT '{}'::jsonb,
    vende_produtos boolean NOT NULL DEFAULT false,
    tipos_produto text[] NOT NULL DEFAULT '{}',
    regras_limite text NOT NULL DEFAULT '',
    criado_em timestamptz NOT NULL DEFAULT now(),
    atualizado_em timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE catalogo_itens (
    id uuid PRIMARY KEY,
    agente_id uuid NOT NULL REFERENCES agentes (id) ON DELETE CASCADE,
    nome text NOT NULL,
    nome_normalizado text NOT NULL,
    tipo text NOT NULL CHECK (tipo IN ('servico', 'produto_fisico', 'produto_virtual', 'imovel')),
    preco_centavos bigint NOT NULL CHECK (preco_centavos >= 0),
    duracao integer CHECK (duracao IS NULL OR duracao > 0),
    duracao_unidade text NOT NULL DEFAULT '' CHECK (duracao_unidade IN ('', 'minuto', 'hora', 'dia')),
    link text NOT NULL DEFAULT '',
    ativo boolean NOT NULL DEFAULT true,
    criado_em timestamptz NOT NULL DEFAULT now(),
    atualizado_em timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT catalogo_itens_nome_unico UNIQUE (agente_id, nome_normalizado)
);

CREATE TABLE canais (
    id uuid PRIMARY KEY,
    agente_id uuid NOT NULL REFERENCES agentes (id) ON DELETE CASCADE,
    tipo text NOT NULL CHECK (tipo IN ('whatsapp', 'messenger', 'instagram', 'widget')),
    status text NOT NULL DEFAULT 'desconectado' CHECK (status IN ('desconectado', 'conectado', 'erro')),
    identificador_externo text NOT NULL DEFAULT '',
    credenciais_cifradas bytea,
    criado_em timestamptz NOT NULL DEFAULT now(),
    atualizado_em timestamptz NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX canais_externo_unico ON canais (tipo, identificador_externo) WHERE identificador_externo <> '';

CREATE TABLE conversas (
    id uuid PRIMARY KEY,
    agente_id uuid NOT NULL REFERENCES agentes (id) ON DELETE CASCADE,
    canal_id uuid NOT NULL REFERENCES canais (id) ON DELETE CASCADE,
    contato_externo text NOT NULL,
    criado_em timestamptz NOT NULL DEFAULT now(),
    atualizado_em timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT conversas_contato_unico UNIQUE (agente_id, canal_id, contato_externo)
);

CREATE TABLE mensagens (
    id uuid PRIMARY KEY,
    conversa_id uuid NOT NULL REFERENCES conversas (id) ON DELETE CASCADE,
    direcao text NOT NULL CHECK (direcao IN ('entrada', 'saida')),
    conteudo text NOT NULL,
    status_envio text NOT NULL DEFAULT 'recebida' CHECK (status_envio IN ('recebida', 'pendente', 'enviada', 'entregue', 'erro')),
    criado_em timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX mensagens_conversa_criado_idx ON mensagens (conversa_id, criado_em);

CREATE TABLE planos (
    codigo text PRIMARY KEY CHECK (codigo IN ('mensal', 'anual')),
    preco_centavos bigint NOT NULL CHECK (preco_centavos >= 0),
    periodicidade_meses integer NOT NULL CHECK (periodicidade_meses > 0)
);

CREATE TABLE assinaturas (
    id uuid PRIMARY KEY,
    agente_id uuid NOT NULL REFERENCES agentes (id) ON DELETE CASCADE,
    plano text NOT NULL REFERENCES planos (codigo),
    status text NOT NULL DEFAULT 'pendente' CHECK (status IN ('pendente', 'ativa', 'expirada', 'cancelada')),
    inicio_em timestamptz,
    fim_em timestamptz,
    gateway_id text NOT NULL DEFAULT '',
    criado_em timestamptz NOT NULL DEFAULT now(),
    atualizado_em timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX assinaturas_agente_idx ON assinaturas (agente_id, status);

CREATE TABLE pagamentos (
    id uuid PRIMARY KEY,
    assinatura_id uuid NOT NULL REFERENCES assinaturas (id) ON DELETE CASCADE,
    gateway text NOT NULL DEFAULT 'efipay',
    gateway_id text NOT NULL,
    tipo text NOT NULL DEFAULT 'assinatura',
    valor_centavos bigint NOT NULL CHECK (valor_centavos >= 0),
    status text NOT NULL CHECK (status IN ('pendente', 'pago', 'falhou', 'estornado')),
    pago_em timestamptz,
    payload jsonb NOT NULL DEFAULT '{}'::jsonb,
    criado_em timestamptz NOT NULL DEFAULT now(),
    atualizado_em timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT pagamentos_gateway_unico UNIQUE (gateway, gateway_id)
);

CREATE TABLE webhook_eventos (
    id uuid PRIMARY KEY,
    origem text NOT NULL,
    chave text NOT NULL,
    payload jsonb NOT NULL DEFAULT '{}'::jsonb,
    processado_em timestamptz,
    criado_em timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT webhook_eventos_chave_unica UNIQUE (origem, chave)
);
