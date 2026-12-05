ALTER TABLE periodo_letivo
    ADD COLUMN ano_letivo INTEGER;

UPDATE periodo_letivo
SET ano_letivo = EXTRACT(YEAR FROM data_inicio)::INTEGER;

ALTER TABLE periodo_letivo
    ALTER COLUMN ano_letivo SET NOT NULL,
    ADD CONSTRAINT periodo_letivo_ano_letivo_check CHECK (ano_letivo >= 2000),
    ADD CONSTRAINT periodo_letivo_ano_ordem_unique UNIQUE (ano_letivo, ordem);

UPDATE avaliacao
SET nota_maxima = nota_maxima * 100
WHERE nota_maxima BETWEEN 1 AND 10;

UPDATE nota_registro AS n
SET valor = n.valor * 100
FROM avaliacao AS a
WHERE n.avaliacao_id = a.id
  AND a.nota_maxima <= 1000
  AND n.valor BETWEEN 1 AND 10;

UPDATE consolidado_periodo
SET media_calculada = media_calculada * 100
WHERE media_calculada BETWEEN 1 AND 10;

ALTER TABLE avaliacao
    ALTER COLUMN turma_id SET NOT NULL,
    ADD CONSTRAINT avaliacao_turma_fk FOREIGN KEY (turma_id) REFERENCES turma (id),
    ADD CONSTRAINT avaliacao_disciplina_fk FOREIGN KEY (disciplina_id) REFERENCES disciplina (id),
    DROP CONSTRAINT avaliacao_nota_maxima_check,
    ADD CONSTRAINT avaliacao_nota_maxima_check CHECK (nota_maxima BETWEEN 1 AND 1000);

ALTER TABLE nota_registro
    ADD CONSTRAINT nota_registro_aluno_fk FOREIGN KEY (aluno_id) REFERENCES aluno (id),
    DROP CONSTRAINT nota_registro_valor_check,
    ADD CONSTRAINT nota_registro_valor_check CHECK (valor BETWEEN 0 AND 1000);

ALTER TABLE consolidado_periodo
    ADD CONSTRAINT consolidado_aluno_fk FOREIGN KEY (aluno_id) REFERENCES aluno (id),
    ADD CONSTRAINT consolidado_disciplina_fk FOREIGN KEY (disciplina_id) REFERENCES disciplina (id),
    ADD CONSTRAINT consolidado_media_check CHECK (media_calculada BETWEEN 0 AND 1000);

CREATE INDEX idx_consolidado_periodo_disciplina
    ON consolidado_periodo (disciplina_id);

CREATE FUNCTION validar_integridade_avaliacao() RETURNS TRIGGER AS $$
DECLARE
    ano_turma INTEGER;
    ano_periodo INTEGER;
    instituicao_turma UUID;
    instituicao_disciplina UUID;
    inicio_periodo TIMESTAMPTZ;
    fim_periodo TIMESTAMPTZ;
BEGIN
    SELECT t.ano_letivo, t.instituicao_id, p.ano_letivo, p.data_inicio, p.data_fim
    INTO ano_turma, instituicao_turma, ano_periodo, inicio_periodo, fim_periodo
    FROM turma AS t
    JOIN periodo_letivo AS p ON p.id = NEW.periodo_letivo_id
    WHERE t.id = NEW.turma_id;

    SELECT d.instituicao_id
    INTO instituicao_disciplina
    FROM disciplina AS d
    WHERE d.id = NEW.disciplina_id;

    IF ano_turma IS NULL OR ano_periodo IS NULL OR instituicao_disciplina IS NULL THEN
        RAISE EXCEPTION 'turma, período e disciplina da avaliação devem existir';
    END IF;
    IF ano_turma <> ano_periodo THEN
        RAISE EXCEPTION 'o período letivo e a turma devem pertencer ao mesmo ano letivo';
    END IF;
    IF instituicao_turma <> instituicao_disciplina THEN
        RAISE EXCEPTION 'a disciplina e a turma devem pertencer à mesma instituição';
    END IF;
    IF NEW.data_aplicacao < inicio_periodo OR NEW.data_aplicacao > fim_periodo THEN
        RAISE EXCEPTION 'a avaliação deve ocorrer dentro das datas do período letivo';
    END IF;
    IF EXISTS (
        SELECT 1 FROM nota_registro
        WHERE avaliacao_id = NEW.id AND valor > NEW.nota_maxima
    ) THEN
        RAISE EXCEPTION 'a nota máxima não pode ser menor que uma nota já lançada';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER avaliacao_integridade_trigger
    BEFORE INSERT OR UPDATE OF turma_id, disciplina_id, periodo_letivo_id, nota_maxima, data_aplicacao
    ON avaliacao
    FOR EACH ROW EXECUTE FUNCTION validar_integridade_avaliacao();

CREATE FUNCTION validar_nota_registro() RETURNS TRIGGER AS $$
DECLARE
    nota_maxima_avaliacao INTEGER;
BEGIN
    SELECT nota_maxima
    INTO nota_maxima_avaliacao
    FROM avaliacao
    WHERE id = NEW.avaliacao_id;

    IF nota_maxima_avaliacao IS NULL THEN
        RAISE EXCEPTION 'a avaliação da nota deve existir';
    END IF;
    IF NEW.valor > nota_maxima_avaliacao THEN
        RAISE EXCEPTION 'a nota não pode exceder a nota máxima da avaliação';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER nota_registro_limite_trigger
    BEFORE INSERT OR UPDATE OF avaliacao_id, valor
    ON nota_registro
    FOR EACH ROW EXECUTE FUNCTION validar_nota_registro();

CREATE FUNCTION validar_atualizacao_integridade_academica() RETURNS TRIGGER AS $$
BEGIN
    IF TG_TABLE_NAME = 'turma' THEN
        IF EXISTS (
            SELECT 1
            FROM avaliacao AS a
            JOIN periodo_letivo AS p ON p.id = a.periodo_letivo_id
            JOIN disciplina AS d ON d.id = a.disciplina_id
            WHERE a.turma_id = OLD.id
                AND (p.ano_letivo <> NEW.ano_letivo OR d.instituicao_id <> NEW.instituicao_id)
        ) THEN
            RAISE EXCEPTION 'a turma não pode ser alterada para um ano/instituição incompatível com avaliações existentes';
        END IF;
    ELSIF TG_TABLE_NAME = 'disciplina' THEN
        IF EXISTS (
            SELECT 1
            FROM avaliacao AS a
            JOIN turma AS t ON t.id = a.turma_id
            WHERE a.disciplina_id = OLD.id AND t.instituicao_id <> NEW.instituicao_id
        ) THEN
            RAISE EXCEPTION 'a disciplina não pode ser transferida para uma instituição incompatível com avaliações existentes';
        END IF;
    ELSIF TG_TABLE_NAME = 'periodo_letivo' THEN
        IF EXISTS (
            SELECT 1
            FROM avaliacao AS a
            JOIN turma AS t ON t.id = a.turma_id
            WHERE a.periodo_letivo_id = OLD.id
                AND (
                    t.ano_letivo <> NEW.ano_letivo
                    OR a.data_aplicacao < NEW.data_inicio
                    OR a.data_aplicacao > NEW.data_fim
                )
        ) THEN
            RAISE EXCEPTION 'o período não pode ser alterado de forma incompatível com avaliações existentes';
        END IF;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER turma_avaliacao_integridade_trigger
    BEFORE UPDATE OF ano_letivo, instituicao_id ON turma
    FOR EACH ROW EXECUTE FUNCTION validar_atualizacao_integridade_academica();

CREATE TRIGGER disciplina_avaliacao_integridade_trigger
    BEFORE UPDATE OF instituicao_id ON disciplina
    FOR EACH ROW EXECUTE FUNCTION validar_atualizacao_integridade_academica();

CREATE TRIGGER periodo_avaliacao_integridade_trigger
    BEFORE UPDATE OF ano_letivo, data_inicio, data_fim ON periodo_letivo
    FOR EACH ROW EXECUTE FUNCTION validar_atualizacao_integridade_academica();

CREATE FUNCTION validar_integridade_consolidado_periodo() RETURNS TRIGGER AS $$
DECLARE
    instituicao_aluno UUID;
    instituicao_disciplina UUID;
BEGIN
    SELECT instituicao_id INTO instituicao_aluno
    FROM aluno WHERE id = NEW.aluno_id;
    SELECT instituicao_id INTO instituicao_disciplina
    FROM disciplina WHERE id = NEW.disciplina_id;
    IF instituicao_aluno IS NULL OR instituicao_disciplina IS NULL
        OR instituicao_aluno <> instituicao_disciplina THEN
        RAISE EXCEPTION 'aluno e disciplina do consolidado devem pertencer à mesma instituição';
    END IF;
    IF NOT EXISTS (
        SELECT 1
        FROM nota_registro AS n
        JOIN avaliacao AS a ON a.id = n.avaliacao_id
        JOIN turma AS t ON t.id = a.turma_id
        JOIN periodo_letivo AS p ON p.id = a.periodo_letivo_id
        JOIN matricula AS m ON m.aluno_id = n.aluno_id AND m.turma_id = t.id
        WHERE n.aluno_id = NEW.aluno_id
            AND a.disciplina_id = NEW.disciplina_id
            AND a.periodo_letivo_id = NEW.periodo_letivo_id
            AND t.ano_letivo = p.ano_letivo
            AND m.status <> 'CANCELADA'
    ) THEN
        RAISE EXCEPTION 'o consolidado exige avaliação e matrícula correspondentes';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER consolidado_periodo_integridade_trigger
    BEFORE INSERT OR UPDATE OF aluno_id, disciplina_id, periodo_letivo_id
    ON consolidado_periodo
    FOR EACH ROW EXECUTE FUNCTION validar_integridade_consolidado_periodo();
