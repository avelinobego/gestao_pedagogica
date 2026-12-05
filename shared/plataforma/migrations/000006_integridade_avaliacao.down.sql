DROP TRIGGER IF EXISTS nota_registro_limite_trigger ON nota_registro;
DROP FUNCTION IF EXISTS validar_nota_registro();

DROP TRIGGER IF EXISTS consolidado_periodo_integridade_trigger ON consolidado_periodo;
DROP FUNCTION IF EXISTS validar_integridade_consolidado_periodo();

DROP TRIGGER IF EXISTS periodo_avaliacao_integridade_trigger ON periodo_letivo;
DROP TRIGGER IF EXISTS disciplina_avaliacao_integridade_trigger ON disciplina;
DROP TRIGGER IF EXISTS turma_avaliacao_integridade_trigger ON turma;
DROP FUNCTION IF EXISTS validar_atualizacao_integridade_academica();

DROP TRIGGER IF EXISTS avaliacao_integridade_trigger ON avaliacao;
DROP FUNCTION IF EXISTS validar_integridade_avaliacao();

DROP INDEX IF EXISTS idx_consolidado_periodo_disciplina;

ALTER TABLE consolidado_periodo
    DROP CONSTRAINT IF EXISTS consolidado_media_check,
    DROP CONSTRAINT IF EXISTS consolidado_disciplina_fk,
    DROP CONSTRAINT IF EXISTS consolidado_aluno_fk;

ALTER TABLE nota_registro
    DROP CONSTRAINT IF EXISTS nota_registro_valor_check,
    DROP CONSTRAINT IF EXISTS nota_registro_aluno_fk;
ALTER TABLE nota_registro
    ADD CONSTRAINT nota_registro_valor_check CHECK (valor >= 0);

ALTER TABLE avaliacao
    DROP CONSTRAINT IF EXISTS avaliacao_nota_maxima_check,
    DROP CONSTRAINT IF EXISTS avaliacao_disciplina_fk,
    DROP CONSTRAINT IF EXISTS avaliacao_turma_fk;
ALTER TABLE avaliacao
    ADD CONSTRAINT avaliacao_nota_maxima_check CHECK (nota_maxima > 0);

ALTER TABLE periodo_letivo
    DROP CONSTRAINT IF EXISTS periodo_letivo_ano_ordem_unique,
    DROP CONSTRAINT IF EXISTS periodo_letivo_ano_letivo_check,
    DROP COLUMN IF EXISTS ano_letivo;
