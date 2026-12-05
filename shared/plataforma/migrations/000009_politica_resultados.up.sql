CREATE TABLE politica_avaliacao (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    instituicao_id UUID NOT NULL REFERENCES instituicao_ensino (id),
    ano_letivo INTEGER NOT NULL CHECK (ano_letivo >= 2000),
    versao INTEGER NOT NULL CHECK (versao > 0),
    media_aprovacao INTEGER CHECK (media_aprovacao BETWEEN 1 AND 1000),
    frequencia_minima INTEGER CHECK (frequencia_minima BETWEEN 0 AND 10000),
    media_minima_recuperacao INTEGER CHECK (media_minima_recuperacao BETWEEN 0 AND 1000),
    escopo_recuperacao VARCHAR(20) CHECK (escopo_recuperacao IN ('PERIODO', 'ANUAL')),
    metodo_media_anual VARCHAR(30) CHECK (metodo_media_anual IN ('MEDIA_PERIODOS', 'PESO_AVALIACOES')),
    formula_recuperacao VARCHAR(30) CHECK (formula_recuperacao IN ('MAIOR_NOTA', 'MEDIA_ARITMETICA', 'SUBSTITUI_NOTA')),
    status VARCHAR(20) NOT NULL DEFAULT 'RASCUNHO'
        CHECK (status IN ('RASCUNHO', 'ATIVA', 'ARQUIVADA')),
    criado_por UUID NOT NULL REFERENCES usuario (id),
    criado_em TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (instituicao_id, ano_letivo, versao),
    UNIQUE (id, instituicao_id, ano_letivo),
    CHECK (
        status <> 'ATIVA'
        OR (
            media_aprovacao IS NOT NULL
            AND frequencia_minima IS NOT NULL
            AND media_minima_recuperacao IS NOT NULL
            AND escopo_recuperacao IS NOT NULL
            AND metodo_media_anual IS NOT NULL
            AND formula_recuperacao IS NOT NULL
            AND media_minima_recuperacao < media_aprovacao
        )
    )
);

CREATE UNIQUE INDEX uq_politica_avaliacao_ativa
    ON politica_avaliacao (instituicao_id, ano_letivo)
    WHERE status = 'ATIVA';

CREATE TABLE fechamento_letivo (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    instituicao_id UUID NOT NULL REFERENCES instituicao_ensino (id),
    ano_letivo INTEGER NOT NULL CHECK (ano_letivo >= 2000),
    politica_id UUID NOT NULL,
    fechado_por UUID NOT NULL REFERENCES usuario (id),
    fechado_em TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (instituicao_id, ano_letivo),
    FOREIGN KEY (politica_id, instituicao_id, ano_letivo)
        REFERENCES politica_avaliacao (id, instituicao_id, ano_letivo)
);

CREATE TABLE nota_recuperacao (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    instituicao_id UUID NOT NULL REFERENCES instituicao_ensino (id),
    ano_letivo INTEGER NOT NULL CHECK (ano_letivo >= 2000),
    turma_id UUID NOT NULL REFERENCES turma (id),
    aluno_id UUID NOT NULL REFERENCES aluno (id),
    disciplina_id UUID NOT NULL REFERENCES disciplina (id),
    periodo_letivo_id UUID REFERENCES periodo_letivo (id),
    valor INTEGER NOT NULL CHECK (valor BETWEEN 0 AND 1000),
    observacao TEXT NOT NULL DEFAULT '' CHECK (char_length(observacao) <= 2000),
    lancado_por UUID NOT NULL REFERENCES usuario (id),
    lancado_em TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    atualizado_em TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CHECK (periodo_letivo_id IS NULL OR periodo_letivo_id <> '00000000-0000-0000-0000-000000000000')
);

CREATE UNIQUE INDEX uq_nota_recuperacao_aluno_disciplina_periodo
    ON nota_recuperacao (
        turma_id, aluno_id, disciplina_id,
        COALESCE(periodo_letivo_id, '00000000-0000-0000-0000-000000000000'::UUID)
    );
CREATE INDEX idx_nota_recuperacao_instituicao_ano
    ON nota_recuperacao (instituicao_id, ano_letivo, turma_id);

CREATE TABLE resultado_academico (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    sequencia BIGINT GENERATED ALWAYS AS IDENTITY UNIQUE,
    politica_id UUID NOT NULL,
    instituicao_id UUID NOT NULL REFERENCES instituicao_ensino (id),
    ano_letivo INTEGER NOT NULL CHECK (ano_letivo >= 2000),
    turma_id UUID NOT NULL REFERENCES turma (id),
    aluno_id UUID NOT NULL REFERENCES aluno (id),
    disciplina_id UUID NOT NULL REFERENCES disciplina (id),
    media_regular INTEGER CHECK (media_regular BETWEEN 0 AND 1000),
    frequencia_percentual INTEGER CHECK (frequencia_percentual BETWEEN 0 AND 10000),
    nota_recuperacao INTEGER CHECK (nota_recuperacao BETWEEN 0 AND 1000),
    media_final INTEGER CHECK (media_final BETWEEN 0 AND 1000),
    status VARCHAR(20) NOT NULL CHECK (status IN ('EM_ANDAMENTO', 'APROVADO', 'REPROVADO', 'RECUPERACAO')),
    calculado_em TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (politica_id, instituicao_id, ano_letivo)
        REFERENCES politica_avaliacao (id, instituicao_id, ano_letivo)
);

CREATE INDEX idx_resultado_academico_aluno_disciplina
    ON resultado_academico (turma_id, aluno_id, disciplina_id, calculado_em DESC);

CREATE TABLE resultado_academico_periodo (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    resultado_id UUID NOT NULL REFERENCES resultado_academico (id) ON DELETE CASCADE,
    periodo_letivo_id UUID NOT NULL REFERENCES periodo_letivo (id),
    media_regular INTEGER CHECK (media_regular BETWEEN 0 AND 1000),
    nota_recuperacao INTEGER CHECK (nota_recuperacao BETWEEN 0 AND 1000),
    media_final INTEGER CHECK (media_final BETWEEN 0 AND 1000),
    UNIQUE (resultado_id, periodo_letivo_id)
);

CREATE TABLE resultado_geral_academico (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    sequencia BIGINT GENERATED ALWAYS AS IDENTITY UNIQUE,
    politica_id UUID NOT NULL,
    instituicao_id UUID NOT NULL REFERENCES instituicao_ensino (id),
    ano_letivo INTEGER NOT NULL CHECK (ano_letivo >= 2000),
    turma_id UUID NOT NULL REFERENCES turma (id),
    aluno_id UUID NOT NULL REFERENCES aluno (id),
    status VARCHAR(20) NOT NULL CHECK (status IN ('EM_ANDAMENTO', 'APROVADO', 'REPROVADO', 'RECUPERACAO')),
    calculado_em TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (politica_id, instituicao_id, ano_letivo)
        REFERENCES politica_avaliacao (id, instituicao_id, ano_letivo)
);

CREATE INDEX idx_resultado_geral_aluno
    ON resultado_geral_academico (turma_id, aluno_id, sequencia DESC);

CREATE FUNCTION validar_nota_recuperacao_integridade() RETURNS TRIGGER AS $$
DECLARE
    ano_turma INTEGER;
    instituicao_turma UUID;
    instituicao_disciplina UUID;
    ano_periodo INTEGER;
BEGIN
    SELECT ano_letivo, instituicao_id
    INTO ano_turma, instituicao_turma
    FROM turma WHERE id = NEW.turma_id;
    SELECT instituicao_id INTO instituicao_disciplina
    FROM disciplina WHERE id = NEW.disciplina_id;
    IF ano_turma IS NULL OR instituicao_turma <> NEW.instituicao_id
        OR ano_turma <> NEW.ano_letivo OR instituicao_disciplina <> NEW.instituicao_id THEN
        RAISE EXCEPTION 'turma, disciplina e instituição da recuperação devem corresponder ao ano letivo';
    END IF;
    IF NOT EXISTS (
        SELECT 1 FROM matricula
        WHERE aluno_id = NEW.aluno_id AND turma_id = NEW.turma_id AND status <> 'CANCELADA'
    ) THEN
        RAISE EXCEPTION 'o aluno deve possuir matrícula válida na turma da recuperação';
    END IF;
    IF NEW.periodo_letivo_id IS NOT NULL THEN
        SELECT ano_letivo INTO ano_periodo
        FROM periodo_letivo WHERE id = NEW.periodo_letivo_id;
        IF ano_periodo IS NULL OR ano_periodo <> NEW.ano_letivo THEN
            RAISE EXCEPTION 'o período da recuperação deve pertencer ao mesmo ano letivo';
        END IF;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER nota_recuperacao_integridade_trigger
    BEFORE INSERT OR UPDATE OF instituicao_id, ano_letivo, turma_id, aluno_id, disciplina_id, periodo_letivo_id
    ON nota_recuperacao
    FOR EACH ROW EXECUTE FUNCTION validar_nota_recuperacao_integridade();

CREATE FUNCTION validar_resultado_academico_integridade() RETURNS TRIGGER AS $$
DECLARE
    ano_turma INTEGER;
    instituicao_turma UUID;
    instituicao_disciplina UUID;
    instituicao_aluno UUID;
BEGIN
    SELECT ano_letivo, instituicao_id
    INTO ano_turma, instituicao_turma
    FROM turma WHERE id = NEW.turma_id;
    SELECT instituicao_id INTO instituicao_disciplina
    FROM disciplina WHERE id = NEW.disciplina_id;
    SELECT instituicao_id INTO instituicao_aluno
    FROM aluno WHERE id = NEW.aluno_id;
    IF ano_turma IS NULL OR ano_turma <> NEW.ano_letivo
        OR instituicao_turma <> NEW.instituicao_id
        OR instituicao_disciplina <> NEW.instituicao_id
        OR instituicao_aluno <> NEW.instituicao_id THEN
        RAISE EXCEPTION 'turma, aluno, disciplina, instituição e ano do resultado devem corresponder';
    END IF;
    IF NOT EXISTS (
        SELECT 1 FROM matricula
        WHERE aluno_id = NEW.aluno_id AND turma_id = NEW.turma_id AND status <> 'CANCELADA'
    ) THEN
        RAISE EXCEPTION 'o aluno deve possuir matrícula válida na turma do resultado';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER resultado_academico_integridade_trigger
    BEFORE INSERT OR UPDATE OF instituicao_id, ano_letivo, turma_id, aluno_id, disciplina_id
    ON resultado_academico
    FOR EACH ROW EXECUTE FUNCTION validar_resultado_academico_integridade();

CREATE FUNCTION validar_resultado_periodo_integridade() RETURNS TRIGGER AS $$
DECLARE
    ano_resultado INTEGER;
    ano_periodo INTEGER;
BEGIN
    SELECT ano_letivo INTO ano_resultado
    FROM resultado_academico WHERE id = NEW.resultado_id;
    SELECT ano_letivo INTO ano_periodo
    FROM periodo_letivo WHERE id = NEW.periodo_letivo_id;
    IF ano_resultado IS NULL OR ano_periodo IS NULL OR ano_resultado <> ano_periodo THEN
        RAISE EXCEPTION 'o período do resultado deve pertencer ao mesmo ano letivo';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER resultado_academico_periodo_integridade_trigger
    BEFORE INSERT OR UPDATE OF resultado_id, periodo_letivo_id
    ON resultado_academico_periodo
    FOR EACH ROW EXECUTE FUNCTION validar_resultado_periodo_integridade();

CREATE FUNCTION validar_resultado_geral_integridade() RETURNS TRIGGER AS $$
DECLARE
    ano_turma INTEGER;
    instituicao_turma UUID;
    instituicao_aluno UUID;
BEGIN
    SELECT ano_letivo, instituicao_id
    INTO ano_turma, instituicao_turma
    FROM turma WHERE id = NEW.turma_id;
    SELECT instituicao_id INTO instituicao_aluno
    FROM aluno WHERE id = NEW.aluno_id;
    IF ano_turma IS NULL OR ano_turma <> NEW.ano_letivo
        OR instituicao_turma <> NEW.instituicao_id
        OR instituicao_aluno <> NEW.instituicao_id THEN
        RAISE EXCEPTION 'turma, aluno, instituição e ano do resultado geral devem corresponder';
    END IF;
    IF NOT EXISTS (
        SELECT 1 FROM matricula
        WHERE aluno_id = NEW.aluno_id AND turma_id = NEW.turma_id AND status <> 'CANCELADA'
    ) THEN
        RAISE EXCEPTION 'o aluno deve possuir matrícula válida na turma do resultado geral';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER resultado_geral_academico_integridade_trigger
    BEFORE INSERT OR UPDATE OF instituicao_id, ano_letivo, turma_id, aluno_id
    ON resultado_geral_academico
    FOR EACH ROW EXECUTE FUNCTION validar_resultado_geral_integridade();
