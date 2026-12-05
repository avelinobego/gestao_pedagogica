ALTER TABLE nota_registro
    DROP CONSTRAINT IF EXISTS nota_registro_lancado_por_fk;

DROP TABLE IF EXISTS sessao_usuario;
DROP TABLE IF EXISTS usuario_turma;
DROP TABLE IF EXISTS usuario;
