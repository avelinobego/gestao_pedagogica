DROP TRIGGER IF EXISTS resultado_academico_periodo_integridade_trigger ON resultado_academico_periodo;
DROP FUNCTION IF EXISTS validar_resultado_periodo_integridade();
DROP TRIGGER IF EXISTS resultado_geral_academico_integridade_trigger ON resultado_geral_academico;
DROP FUNCTION IF EXISTS validar_resultado_geral_integridade();
DROP TRIGGER IF EXISTS resultado_academico_integridade_trigger ON resultado_academico;
DROP FUNCTION IF EXISTS validar_resultado_academico_integridade();
DROP TRIGGER IF EXISTS nota_recuperacao_integridade_trigger ON nota_recuperacao;
DROP FUNCTION IF EXISTS validar_nota_recuperacao_integridade();

DROP TABLE IF EXISTS resultado_academico_periodo;
DROP TABLE IF EXISTS resultado_geral_academico;
DROP TABLE IF EXISTS resultado_academico;
DROP TABLE IF EXISTS nota_recuperacao;
DROP TABLE IF EXISTS fechamento_letivo;
DROP TABLE IF EXISTS politica_avaliacao;
