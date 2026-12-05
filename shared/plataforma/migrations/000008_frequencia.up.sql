CREATE TABLE frequencia (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    turma_id UUID NOT NULL REFERENCES turma (id),
    periodo_letivo_id UUID NOT NULL REFERENCES periodo_letivo (id),
    aluno_id UUID NOT NULL REFERENCES aluno (id),
    data_aula DATE NOT NULL,
    numero_aula INTEGER NOT NULL CHECK (numero_aula > 0),
    situacao VARCHAR(30) NOT NULL CHECK (
        situacao IN ('PRESENTE', 'AUSENTE', 'AUSENTE_JUSTIFICADA')
    ),
    observacao TEXT NOT NULL DEFAULT '' CHECK (char_length(observacao) <= 2000),
    lancado_por UUID NOT NULL REFERENCES usuario (id),
    lancado_em TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    atualizado_em TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (turma_id, periodo_letivo_id, data_aula, numero_aula, aluno_id)
);

CREATE INDEX idx_frequencia_periodo_turma_data
    ON frequencia (periodo_letivo_id, turma_id, data_aula);
CREATE INDEX idx_frequencia_aluno_periodo
    ON frequencia (aluno_id, periodo_letivo_id);

CREATE FUNCTION validar_frequencia() RETURNS TRIGGER AS $$
DECLARE
    ano_turma INTEGER;
    ano_periodo INTEGER;
    inicio_periodo TIMESTAMPTZ;
    fim_periodo TIMESTAMPTZ;
BEGIN
    SELECT t.ano_letivo, p.ano_letivo, p.data_inicio, p.data_fim
    INTO ano_turma, ano_periodo, inicio_periodo, fim_periodo
    FROM turma AS t
    JOIN periodo_letivo AS p ON p.id = NEW.periodo_letivo_id
    WHERE t.id = NEW.turma_id;

    IF ano_turma IS NULL OR ano_periodo IS NULL THEN
        RAISE EXCEPTION 'turma e período letivo da frequência devem existir';
    END IF;
    IF ano_turma <> ano_periodo THEN
        RAISE EXCEPTION 'a turma e o período da frequência devem pertencer ao mesmo ano letivo';
    END IF;
    IF (NEW.data_aula + TIME '12:00:00') AT TIME ZONE 'UTC' < inicio_periodo
        OR (NEW.data_aula + TIME '12:00:00') AT TIME ZONE 'UTC' > fim_periodo THEN
        RAISE EXCEPTION 'a aula deve ocorrer dentro das datas do período letivo';
    END IF;
    IF NOT EXISTS (
        SELECT 1 FROM matricula
        WHERE aluno_id = NEW.aluno_id AND turma_id = NEW.turma_id
            AND status <> 'CANCELADA'
    ) THEN
        RAISE EXCEPTION 'o aluno deve possuir matrícula válida na turma';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER frequencia_integridade_trigger
    BEFORE INSERT OR UPDATE OF turma_id, periodo_letivo_id, aluno_id, data_aula
    ON frequencia
    FOR EACH ROW EXECUTE FUNCTION validar_frequencia();
