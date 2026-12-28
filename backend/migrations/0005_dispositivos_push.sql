-- Dispositivos para notificações push (FCM/APNs/Web Push): um token por aparelho/navegador.
-- O token é único; ao entrar com outro usuário no mesmo aparelho o registro é transferido (upsert).
CREATE TABLE dispositivos_push (
    id uuid PRIMARY KEY,
    usuario_id uuid NOT NULL REFERENCES usuarios (id) ON DELETE CASCADE,
    token text NOT NULL,
    plataforma text NOT NULL CHECK (plataforma IN ('android', 'ios', 'web')),
    criado_em timestamptz NOT NULL DEFAULT now(),
    atualizado_em timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT dispositivos_push_token_unico UNIQUE (token)
);

CREATE INDEX dispositivos_push_usuario_idx ON dispositivos_push (usuario_id);
