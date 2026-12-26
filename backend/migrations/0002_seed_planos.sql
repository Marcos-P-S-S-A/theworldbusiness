-- Planos de assinatura do TheWorldBusiness.
-- mensal: R$ 199,90/mês (cobrança mensal)
-- anual: R$ 149,90/mês, pago pelo ano inteiro (12 x 149,90 = R$ 1.798,80)
INSERT INTO planos (codigo, preco_centavos, periodicidade_meses)
VALUES ('mensal', 19990, 1),
       ('anual', 179880, 12)
ON CONFLICT (codigo) DO NOTHING;
