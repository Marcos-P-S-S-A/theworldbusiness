-- Chave pública do widget do site para agentes criados antes da demanda 4.1.1-5.
-- O canal widget nasce junto com o agente (store.Agentes.Criar); esta migração
-- preenche identificador_externo vazio com 64 caracteres hexadecimais aleatórios.
-- O índice único parcial canais_externo_unico (tipo, identificador_externo)
-- continua garantindo uma chave por agente.

UPDATE canais
SET identificador_externo = replace(gen_random_uuid()::text, '-', '') || replace(gen_random_uuid()::text, '-', ''),
    atualizado_em = now()
WHERE tipo = 'widget' AND identificador_externo = '';
