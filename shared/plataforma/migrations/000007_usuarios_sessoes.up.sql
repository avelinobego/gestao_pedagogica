CREATE TABLE usuario (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    nome VARCHAR(150) NOT NULL,
    email VARCHAR(254) NOT NULL UNIQUE,
    senha_hash VARCHAR(100) NOT NULL,
    papel VARCHAR(20) NOT NULL CHECK (papel IN ('ADMIN', 'PROFESSOR')),
    ativo BOOLEAN NOT NULL DEFAULT TRUE,
    criado_em TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE usuario_turma (
    usuario_id UUID NOT NULL REFERENCES usuario (id) ON DELETE CASCADE,
    turma_id UUID NOT NULL REFERENCES turma (id) ON DELETE CASCADE,
    PRIMARY KEY (usuario_id, turma_id)
);

CREATE INDEX idx_usuario_turma_turma ON usuario_turma (turma_id);

CREATE TABLE sessao_usuario (
    token_hash CHAR(64) PRIMARY KEY,
    usuario_id UUID NOT NULL REFERENCES usuario (id) ON DELETE CASCADE,
    expira_em TIMESTAMPTZ NOT NULL,
    criado_em TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_sessao_usuario_expira_em ON sessao_usuario (expira_em);

INSERT INTO usuario (id, nome, email, senha_hash, papel, ativo)
VALUES (
    '70000000-0000-0000-0000-000000000001',
    'Usuário histórico de avaliações',
    'historico-avaliacoes@example.invalid',
    '$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy',
    'PROFESSOR',
    FALSE
);

ALTER TABLE nota_registro
    ADD CONSTRAINT nota_registro_lancado_por_fk
    FOREIGN KEY (lancado_por) REFERENCES usuario (id);
