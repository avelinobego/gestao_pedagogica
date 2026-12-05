package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/avelinobego/gestao_pedagogica/domain"
	"github.com/avelinobego/gestao_pedagogica/model"
	"github.com/avelinobego/gestao_pedagogica/shared/plataforma"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

type politicaAvaliacaoRow struct {
	ID                     uuid.UUID            `db:"id"`
	InstituicaoID          uuid.UUID            `db:"instituicao_id"`
	InstituicaoNome        string               `db:"instituicao_nome"`
	AnoLetivo              int                  `db:"ano_letivo"`
	Versao                 int                  `db:"versao"`
	MediaAprovacao         sql.NullInt64        `db:"media_aprovacao"`
	FrequenciaMinima       sql.NullInt64        `db:"frequencia_minima"`
	MediaMinimaRecuperacao sql.NullInt64        `db:"media_minima_recuperacao"`
	EscopoRecuperacao      sql.NullString       `db:"escopo_recuperacao"`
	MetodoMediaAnual       sql.NullString       `db:"metodo_media_anual"`
	FormulaRecuperacao     sql.NullString       `db:"formula_recuperacao"`
	Status                 model.StatusPolitica `db:"status"`
	CriadoPor              uuid.UUID            `db:"criado_por"`
	CriadoEm               time.Time            `db:"criado_em"`
}

func (row politicaAvaliacaoRow) modelo() model.PoliticaAvaliacao {
	politica := model.PoliticaAvaliacao{
		ID: row.ID, InstituicaoID: row.InstituicaoID, InstituicaoNome: row.InstituicaoNome,
		AnoLetivo: row.AnoLetivo, Versao: row.Versao,
		EscopoRecuperacao:  model.EscopoRecuperacao(row.EscopoRecuperacao.String),
		MetodoMediaAnual:   model.MetodoMediaAnual(row.MetodoMediaAnual.String),
		FormulaRecuperacao: model.FormulaRecuperacao(row.FormulaRecuperacao.String),
		Status:             row.Status, CriadoPor: row.CriadoPor, CriadoEm: row.CriadoEm,
	}
	politica.MediaAprovacao = int64Opcional(row.MediaAprovacao)
	politica.FrequenciaMinima = int64Opcional(row.FrequenciaMinima)
	politica.MediaMinimaRecuperacao = int64Opcional(row.MediaMinimaRecuperacao)
	return politica
}

type periodoResultadoRow struct {
	PeriodoID  uuid.UUID     `db:"periodo_letivo_id"`
	Avaliacoes int           `db:"total_avaliacoes"`
	Notas      int           `db:"total_notas"`
	Media      sql.NullInt64 `db:"media"`
}

type resultadoAlunoKey struct {
	TurmaID      uuid.UUID `db:"turma_id"`
	AlunoID      uuid.UUID `db:"aluno_id"`
	DisciplinaID uuid.UUID `db:"disciplina_id"`
	AnoLetivo    int       `db:"ano_letivo"`
}

const selectPoliticaAvaliacao = `
	SELECT p.id, p.instituicao_id, i.nome AS instituicao_nome, p.ano_letivo,
		p.versao, p.media_aprovacao, p.frequencia_minima,
		p.media_minima_recuperacao, p.escopo_recuperacao, p.metodo_media_anual,
		p.formula_recuperacao, p.status, p.criado_por, p.criado_em
	FROM politica_avaliacao AS p
	JOIN instituicao_ensino AS i ON i.id = p.instituicao_id`

func ListarPoliticasAvaliacao(ctx context.Context) ([]model.PoliticaAvaliacao, error) {
	db, err := obterDB(ctx)
	if err != nil {
		return nil, err
	}
	var rows []politicaAvaliacaoRow
	if err := db.SelectContext(ctx, &rows, selectPoliticaAvaliacao+`
		ORDER BY p.ano_letivo DESC, i.nome, p.versao DESC`); err != nil {
		return nil, fmt.Errorf("falha ao listar políticas de avaliação: %w", err)
	}
	politicas := make([]model.PoliticaAvaliacao, len(rows))
	for i := range rows {
		politicas[i] = rows[i].modelo()
	}
	return politicas, nil
}

func ListarAlunosParaRecuperacao(ctx context.Context, turmaID uuid.UUID) ([]model.Aluno, error) {
	db, err := obterDB(ctx)
	if err != nil {
		return nil, err
	}
	alunos := make([]model.Aluno, 0)
	if err := db.SelectContext(ctx, &alunos, `
		SELECT a.id, a.instituicao_id, a.nome, a.nome_social,
			COALESCE(a.cpf, '') AS cpf, COALESCE(a.rg, '') AS rg,
			a.data_nascimento, a.email, a.telefone, a.endereco,
			a.cidade, a.uf, a.status, a.criado_em, a.atualizado_em
		FROM matricula AS m
		JOIN aluno AS a ON a.id = m.aluno_id
		WHERE m.turma_id = $1 AND m.status <> $2
		ORDER BY a.nome`,
		turmaID, model.StatusMatriculaCancelada,
	); err != nil {
		return nil, fmt.Errorf("falha ao listar alunos da turma para recuperação: %w", err)
	}
	return alunos, nil
}

func CriarVersaoPoliticaAvaliacao(
	politica *model.PoliticaAvaliacao,
	usuario model.Usuario,
) plataforma.Handler {
	return func(tx *sqlx.Tx, ctx context.Context) error {
		if politica == nil {
			return errors.New("política de avaliação não pode ser nil")
		}
		if usuario.Papel != model.PapelAdmin || usuario.ID == uuid.Nil {
			return errors.New("apenas administradores podem configurar políticas")
		}
		if politica.ID != uuid.Nil || politica.Status == model.StatusPoliticaAtiva {
			return errors.New("uma nova versão deve ser criada como rascunho")
		}
		politica.Status = model.StatusPoliticaRascunho
		politica.CriadoPor = usuario.ID
		if err := domain.ValidarPoliticaAvaliacao(*politica); err != nil {
			return fmt.Errorf("política de avaliação inválida: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `
			SELECT pg_advisory_xact_lock(hashtext($1), $2)`,
			politica.InstituicaoID.String(), politica.AnoLetivo,
		); err != nil {
			return fmt.Errorf("falha ao bloquear versionamento da política: %w", err)
		}
		if err := tx.GetContext(ctx, &politica.Versao, `
			SELECT COALESCE(MAX(versao), 0) + 1
			FROM politica_avaliacao
			WHERE instituicao_id = $1 AND ano_letivo = $2`,
			politica.InstituicaoID, politica.AnoLetivo,
		); err != nil {
			return fmt.Errorf("falha ao determinar versão da política: %w", err)
		}
		if err := tx.QueryRowxContext(ctx, `
			INSERT INTO politica_avaliacao (
				instituicao_id, ano_letivo, versao, media_aprovacao,
				frequencia_minima, media_minima_recuperacao, escopo_recuperacao,
				metodo_media_anual, formula_recuperacao, status, criado_por
			) VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, ''), NULLIF($8, ''), NULLIF($9, ''), $10, $11)
			RETURNING id, criado_em`,
			politica.InstituicaoID, politica.AnoLetivo, politica.Versao,
			politica.MediaAprovacao, politica.FrequenciaMinima,
			politica.MediaMinimaRecuperacao, politica.EscopoRecuperacao,
			politica.MetodoMediaAnual, politica.FormulaRecuperacao,
			politica.Status, usuario.ID,
		).Scan(&politica.ID, &politica.CriadoEm); err != nil {
			return fmt.Errorf("falha ao criar versão da política: %w", err)
		}
		return nil
	}
}

func AtivarPoliticaAvaliacao(id uuid.UUID, usuario model.Usuario) plataforma.Handler {
	return func(tx *sqlx.Tx, ctx context.Context) error {
		if id == uuid.Nil || usuario.ID == uuid.Nil || usuario.Papel != model.PapelAdmin {
			return errors.New("política e usuário administrador são obrigatórios")
		}
		politicaRow, err := buscarPoliticaPorIDTx(ctx, tx, id, true)
		if err != nil {
			return err
		}
		politica := politicaRow.modelo()
		if politica.Status != model.StatusPoliticaRascunho {
			return errors.New("somente rascunhos podem ser ativados")
		}
		politica.Status = model.StatusPoliticaAtiva
		if err := domain.ValidarPoliticaAvaliacao(politica); err != nil {
			return fmt.Errorf("não é possível ativar a política: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE politica_avaliacao SET status = $3
			WHERE instituicao_id = $1 AND ano_letivo = $2 AND status = $4`,
			politica.InstituicaoID, politica.AnoLetivo,
			model.StatusPoliticaArquivada, model.StatusPoliticaAtiva,
		); err != nil {
			return fmt.Errorf("falha ao arquivar política ativa anterior: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE politica_avaliacao SET status = $2 WHERE id = $1`,
			id, model.StatusPoliticaAtiva,
		); err != nil {
			return fmt.Errorf("falha ao ativar política: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE fechamento_letivo SET politica_id = $3, fechado_por = $4,
				fechado_em = CURRENT_TIMESTAMP
			WHERE instituicao_id = $1 AND ano_letivo = $2`,
			politica.InstituicaoID, politica.AnoLetivo, id, usuario.ID,
		); err != nil {
			return fmt.Errorf("falha ao vincular nova versão ao fechamento: %w", err)
		}
		return recalcularResultadosInstituicaoAnoTx(ctx, tx, politica.InstituicaoID, politica.AnoLetivo)
	}
}

func FecharAnoLetivo(instituicaoID uuid.UUID, ano int, usuario model.Usuario) plataforma.Handler {
	return func(tx *sqlx.Tx, ctx context.Context) error {
		if instituicaoID == uuid.Nil || usuario.ID == uuid.Nil ||
			usuario.Papel != model.PapelAdmin || ano < 2000 {
			return errors.New("instituição, ano letivo e administrador são obrigatórios")
		}
		politica, err := buscarPoliticaAtivaTx(ctx, tx, instituicaoID, ano, true)
		if err != nil {
			return fmt.Errorf("não há política ativa para o fechamento: %w", err)
		}
		if err := domain.ValidarPoliticaAvaliacao(politica.modelo()); err != nil {
			return fmt.Errorf("política ativa inválida: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO fechamento_letivo (instituicao_id, ano_letivo, politica_id, fechado_por)
			VALUES ($1, $2, $3, $4)
			ON CONFLICT (instituicao_id, ano_letivo)
			DO UPDATE SET politica_id = EXCLUDED.politica_id,
				fechado_por = EXCLUDED.fechado_por, fechado_em = CURRENT_TIMESTAMP`,
			instituicaoID, ano, politica.ID, usuario.ID,
		); err != nil {
			return fmt.Errorf("falha ao fechar ano letivo: %w", err)
		}
		return recalcularResultadosInstituicaoAnoTx(ctx, tx, instituicaoID, ano)
	}
}

func RegistrarNotaRecuperacao(
	nota model.NotaRecuperacao,
	usuario model.Usuario,
) plataforma.Handler {
	return func(tx *sqlx.Tx, ctx context.Context) error {
		if usuario.ID == uuid.Nil || (usuario.Papel != model.PapelAdmin && usuario.Papel != model.PapelProfessor) {
			return errors.New("perfil sem permissão para registrar recuperação")
		}
		var contexto struct {
			InstituicaoID uuid.UUID `db:"instituicao_id"`
			AnoLetivo     int       `db:"ano_letivo"`
		}
		if err := tx.GetContext(ctx, &contexto, `
			SELECT instituicao_id, ano_letivo FROM turma WHERE id = $1 FOR SHARE`,
			nota.TurmaID,
		); err != nil {
			return fmt.Errorf("falha ao validar turma da recuperação: %w", err)
		}
		if usuario.Papel == model.PapelProfessor {
			var autorizado bool
			if err := tx.GetContext(ctx, &autorizado, `
				SELECT EXISTS (SELECT 1 FROM usuario_turma WHERE usuario_id = $1 AND turma_id = $2)`,
				usuario.ID, nota.TurmaID,
			); err != nil {
				return fmt.Errorf("falha ao validar acesso do professor: %w", err)
			}
			if !autorizado {
				return sql.ErrNoRows
			}
		}
		politicaRow, err := buscarPoliticaAtivaTx(ctx, tx, contexto.InstituicaoID, contexto.AnoLetivo, true)
		if err != nil {
			return fmt.Errorf("não há política ativa para a recuperação: %w", err)
		}
		nota.InstituicaoID = contexto.InstituicaoID
		nota.AnoLetivo = contexto.AnoLetivo
		nota.LancadoPor = usuario.ID
		if err := domain.ValidarNotaRecuperacao(nota, politicaRow.modelo()); err != nil {
			return fmt.Errorf("nota de recuperação inválida: %w", err)
		}
		var anoFechado bool
		if err := tx.GetContext(ctx, &anoFechado, `
			SELECT EXISTS (
				SELECT 1 FROM fechamento_letivo
				WHERE instituicao_id = $1 AND ano_letivo = $2
			)`, contexto.InstituicaoID, contexto.AnoLetivo,
		); err != nil {
			return fmt.Errorf("falha ao validar fechamento letivo da recuperação: %w", err)
		}
		if !anoFechado {
			return errors.New("o ano letivo precisa estar fechado antes do lançamento da recuperação")
		}
		if err := validarElegibilidadeRecuperacaoTx(ctx, tx, nota, politicaRow.modelo()); err != nil {
			return err
		}
		var disciplinaValida bool
		if err := tx.GetContext(ctx, &disciplinaValida, `
			SELECT EXISTS (
				SELECT 1 FROM disciplina
				WHERE id = $1 AND instituicao_id = $2
			)`, nota.DisciplinaID, contexto.InstituicaoID,
		); err != nil {
			return fmt.Errorf("falha ao validar disciplina da recuperação: %w", err)
		}
		if !disciplinaValida {
			return errors.New("disciplina incompatível com a instituição da turma")
		}
		if nota.PeriodoLetivoID != nil {
			var anoPeriodo int
			if err := tx.GetContext(ctx, &anoPeriodo, `
				SELECT ano_letivo FROM periodo_letivo WHERE id = $1`,
				*nota.PeriodoLetivoID,
			); err != nil {
				return fmt.Errorf("falha ao validar período da recuperação: %w", err)
			}
			if anoPeriodo != contexto.AnoLetivo {
				return errors.New("período de recuperação incompatível com o ano da turma")
			}
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO nota_recuperacao (
				instituicao_id, ano_letivo, turma_id, aluno_id,
				disciplina_id, periodo_letivo_id, valor, observacao, lancado_por
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
			ON CONFLICT (
				turma_id, aluno_id, disciplina_id,
				(COALESCE(periodo_letivo_id, '00000000-0000-0000-0000-000000000000'::UUID))
			) DO UPDATE SET valor = EXCLUDED.valor,
				observacao = EXCLUDED.observacao, lancado_por = EXCLUDED.lancado_por,
				atualizado_em = CURRENT_TIMESTAMP`,
			contexto.InstituicaoID, contexto.AnoLetivo, nota.TurmaID, nota.AlunoID,
			nota.DisciplinaID, nota.PeriodoLetivoID, nota.Valor, strings.TrimSpace(nota.Observacao), usuario.ID,
		); err != nil {
			return fmt.Errorf("falha ao registrar nota de recuperação: %w", err)
		}
		return atualizarResultadoAcademicoTx(
			ctx, tx, nota.TurmaID, nota.AlunoID, nota.DisciplinaID, contexto.AnoLetivo,
		)
	}
}

func validarElegibilidadeRecuperacaoTx(
	ctx context.Context,
	tx *sqlx.Tx,
	nota model.NotaRecuperacao,
	politica model.PoliticaAvaliacao,
) error {
	var jaLancada bool
	if err := tx.GetContext(ctx, &jaLancada, `
		SELECT EXISTS (
			SELECT 1 FROM nota_recuperacao
			WHERE turma_id = $1 AND aluno_id = $2 AND disciplina_id = $3
				AND periodo_letivo_id IS NOT DISTINCT FROM $4
		)`,
		nota.TurmaID, nota.AlunoID, nota.DisciplinaID, nota.PeriodoLetivoID,
	); err != nil {
		return fmt.Errorf("falha ao verificar recuperação existente: %w", err)
	}
	if jaLancada {
		return nil
	}
	var resultado struct {
		ID                   uuid.UUID     `db:"id"`
		MediaRegular         sql.NullInt64 `db:"media_regular"`
		FrequenciaPercentual sql.NullInt64 `db:"frequencia_percentual"`
	}
	if err := tx.GetContext(ctx, &resultado, `
		SELECT id, media_regular, frequencia_percentual
		FROM resultado_academico
		WHERE turma_id = $1 AND aluno_id = $2 AND disciplina_id = $3 AND ano_letivo = $4
		ORDER BY sequencia DESC LIMIT 1`,
		nota.TurmaID, nota.AlunoID, nota.DisciplinaID, nota.AnoLetivo,
	); err != nil {
		return fmt.Errorf("não há resultado fechado para validar elegibilidade à recuperação: %w", err)
	}
	if !resultado.MediaRegular.Valid || !resultado.FrequenciaPercentual.Valid {
		return errors.New("notas e frequência ainda não permitem calcular a elegibilidade à recuperação")
	}
	if politica.EscopoRecuperacao == model.RecuperacaoAnual {
		if !domain.ElegivelParaRecuperacao(
			politica, int(resultado.MediaRegular.Int64), int(resultado.FrequenciaPercentual.Int64),
		) {
			return errors.New("aluno não atende aos critérios configurados para recuperação anual")
		}
		return nil
	}
	if nota.PeriodoLetivoID == nil {
		return errors.New("informe o período da recuperação")
	}
	var mediaPeriodo sql.NullInt64
	if err := tx.GetContext(ctx, &mediaPeriodo, `
		SELECT media_regular FROM resultado_academico_periodo
		WHERE resultado_id = $1 AND periodo_letivo_id = $2`,
		resultado.ID, *nota.PeriodoLetivoID,
	); err != nil {
		return fmt.Errorf("não há resultado do período para validar a recuperação: %w", err)
	}
	if !mediaPeriodo.Valid || !domain.ElegivelParaRecuperacao(
		politica, int(mediaPeriodo.Int64), int(resultado.FrequenciaPercentual.Int64),
	) {
		return errors.New("aluno não atende aos critérios configurados para recuperação do período")
	}
	return nil
}

func recalcularResultadosInstituicaoAnoTx(
	ctx context.Context,
	tx *sqlx.Tx,
	instituicaoID uuid.UUID,
	ano int,
) error {
	var alunos []resultadoAlunoKey
	if err := tx.SelectContext(ctx, &alunos, `
		SELECT DISTINCT t.id AS turma_id, m.aluno_id, av.disciplina_id, t.ano_letivo
		FROM turma AS t
		JOIN matricula AS m ON m.turma_id = t.id
		JOIN avaliacao AS av ON av.turma_id = t.id
		WHERE t.instituicao_id = $1 AND t.ano_letivo = $2 AND m.status <> $3
		ORDER BY t.id, m.aluno_id, av.disciplina_id`,
		instituicaoID, ano, model.StatusMatriculaCancelada,
	); err != nil {
		return fmt.Errorf("falha ao listar resultados para recálculo: %w", err)
	}
	for _, aluno := range alunos {
		if err := atualizarResultadoAcademicoTx(
			ctx, tx, aluno.TurmaID, aluno.AlunoID, aluno.DisciplinaID, aluno.AnoLetivo,
		); err != nil {
			return err
		}
	}
	return nil
}

func atualizarResultadoAcademicoTx(
	ctx context.Context,
	tx *sqlx.Tx,
	turmaID, alunoID, disciplinaID uuid.UUID,
	ano int,
) error {
	var politica politicaAvaliacaoRow
	if err := tx.GetContext(ctx, &politica, selectPoliticaAvaliacao+`
		JOIN fechamento_letivo AS f
			ON f.politica_id = p.id AND f.instituicao_id = p.instituicao_id
			AND f.ano_letivo = p.ano_letivo
		JOIN turma AS t ON t.instituicao_id = p.instituicao_id AND t.ano_letivo = p.ano_letivo
		WHERE t.id = $1 AND p.status = $2`,
		turmaID, model.StatusPoliticaAtiva,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return fmt.Errorf("falha ao carregar política para recálculo: %w", err)
	}
	politicaModel := politica.modelo()
	var periodosDB []periodoResultadoRow
	if err := tx.SelectContext(ctx, &periodosDB, `
		SELECT p.id AS periodo_letivo_id, COUNT(av.id) AS total_avaliacoes,
			COUNT(n.id) AS total_notas,
			ROUND(
				SUM(n.valor::NUMERIC * av.peso) FILTER (WHERE n.id IS NOT NULL)
				/ NULLIF(SUM(av.peso) FILTER (WHERE n.id IS NOT NULL), 0)
			)::INTEGER AS media
		FROM periodo_letivo AS p
		LEFT JOIN avaliacao AS av
			ON av.periodo_letivo_id = p.id AND av.turma_id = $1 AND av.disciplina_id = $3
		LEFT JOIN nota_registro AS n
			ON n.avaliacao_id = av.id AND n.aluno_id = $2
		WHERE p.ano_letivo = $4
		GROUP BY p.id, p.ordem
		ORDER BY p.ordem`,
		turmaID, alunoID, disciplinaID, ano,
	); err != nil {
		return fmt.Errorf("falha ao carregar notas para cálculo: %w", err)
	}
	periodos := make([]domain.PeriodoParaCalculo, len(periodosDB))
	for i, periodo := range periodosDB {
		periodos[i].ID = periodo.PeriodoID
		if periodo.Notas == periodo.Avaliacoes && periodo.Media.Valid {
			media := int(periodo.Media.Int64)
			periodos[i].Media = &media
		}
		var notas []model.NotaPonderada
		if err := tx.SelectContext(ctx, &notas, `
			SELECT n.valor AS valor, av.peso AS peso
			FROM nota_registro AS n
			JOIN avaliacao AS av ON av.id = n.avaliacao_id
			WHERE n.aluno_id = $1 AND av.turma_id = $2
				AND av.disciplina_id = $3 AND av.periodo_letivo_id = $4
			ORDER BY av.data_aplicacao, av.id`,
			alunoID, turmaID, disciplinaID, periodo.PeriodoID,
		); err != nil {
			return fmt.Errorf("falha ao carregar notas ponderadas do período: %w", err)
		}
		periodos[i].Notas = notas
	}

	var frequencia struct {
		Aulas     int `db:"aulas"`
		Presentes int `db:"presentes"`
	}
	if err := tx.GetContext(ctx, &frequencia, `
		SELECT COUNT(*) AS aulas,
			COUNT(*) FILTER (WHERE f.situacao = 'PRESENTE') AS presentes
		FROM frequencia AS f
		JOIN periodo_letivo AS p ON p.id = f.periodo_letivo_id
		WHERE f.turma_id = $1 AND f.aluno_id = $2 AND p.ano_letivo = $3`,
		turmaID, alunoID, ano,
	); err != nil {
		return fmt.Errorf("falha ao calcular frequência anual: %w", err)
	}
	var percentual *int
	if frequencia.Aulas > 0 {
		valor := (frequencia.Presentes*10000 + frequencia.Aulas/2) / frequencia.Aulas
		percentual = &valor
	}

	var recuperacoes []struct {
		PeriodoID sql.NullString `db:"periodo_letivo_id"`
		Valor     int            `db:"valor"`
	}
	if err := tx.SelectContext(ctx, &recuperacoes, `
		SELECT periodo_letivo_id, valor
		FROM nota_recuperacao
		WHERE turma_id = $1 AND aluno_id = $2 AND disciplina_id = $3
			AND ano_letivo = $4
		ORDER BY lancado_em`,
		turmaID, alunoID, disciplinaID, ano,
	); err != nil {
		return fmt.Errorf("falha ao carregar notas de recuperação: %w", err)
	}
	var recuperacaoAnual *int
	recuperacaoPorPeriodo := make(map[uuid.UUID]int)
	for _, recuperacao := range recuperacoes {
		if !recuperacao.PeriodoID.Valid {
			valor := recuperacao.Valor
			recuperacaoAnual = &valor
			continue
		}
		periodoID, err := uuid.Parse(recuperacao.PeriodoID.String)
		if err != nil {
			return fmt.Errorf("identificador de período de recuperação inválido: %w", err)
		}
		recuperacaoPorPeriodo[periodoID] = recuperacao.Valor
	}
	for i := range periodos {
		if nota, ok := recuperacaoPorPeriodo[periodos[i].ID]; ok {
			periodos[i].Recuperacao = &nota
		}
	}

	calculo, err := domain.CalcularResultadoAvaliacao(politicaModel, domain.EntradaResultado{
		AnoFechado:       true,
		Frequencia:       percentual,
		Periodos:         periodos,
		RecuperacaoAnual: recuperacaoAnual,
	})
	if err != nil {
		return fmt.Errorf("falha ao calcular resultado final: %w", err)
	}
	var resultadoID uuid.UUID
	if err := tx.QueryRowxContext(ctx, `
		INSERT INTO resultado_academico (
			politica_id, instituicao_id, ano_letivo, turma_id, aluno_id,
			disciplina_id, media_regular, frequencia_percentual,
			nota_recuperacao, media_final, status
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		RETURNING id`,
		politicaModel.ID, politicaModel.InstituicaoID, politicaModel.AnoLetivo,
		turmaID, alunoID, disciplinaID, calculo.MediaRegular, calculo.Frequencia,
		calculo.NotaRecuperacao, calculo.MediaFinal, calculo.Status,
	).Scan(&resultadoID); err != nil {
		return fmt.Errorf("falha ao persistir resultado acadêmico: %w", err)
	}
	for i, periodo := range periodos {
		var mediaFinal *int
		if i < len(calculo.MediasPeriodos) {
			mediaFinal = calculo.MediasPeriodos[i].Media
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO resultado_academico_periodo (
				resultado_id, periodo_letivo_id, media_regular, nota_recuperacao, media_final
			) VALUES ($1, $2, $3, $4, $5)`,
			resultadoID, periodo.ID, periodo.Media, periodo.Recuperacao, mediaFinal,
		); err != nil {
			return fmt.Errorf("falha ao persistir resultado do período: %w", err)
		}
	}
	return atualizarResultadoGeralAcademicoTx(
		ctx, tx, politicaModel, turmaID, alunoID, ano,
	)
}

func atualizarResultadoGeralAcademicoTx(
	ctx context.Context,
	tx *sqlx.Tx,
	politica model.PoliticaAvaliacao,
	turmaID, alunoID uuid.UUID,
	ano int,
) error {
	var statuses []model.StatusAvaliacao
	if err := tx.SelectContext(ctx, &statuses, `
		SELECT DISTINCT ON (disciplina_id) status
		FROM resultado_academico
		WHERE turma_id = $1 AND aluno_id = $2 AND ano_letivo = $3
		ORDER BY disciplina_id, sequencia DESC`,
		turmaID, alunoID, ano,
	); err != nil {
		return fmt.Errorf("falha ao carregar resultados para consolidação geral: %w", err)
	}
	status := domain.ConsolidarStatusAvaliacao(statuses)
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO resultado_geral_academico (
			politica_id, instituicao_id, ano_letivo, turma_id, aluno_id, status
		) VALUES ($1, $2, $3, $4, $5, $6)`,
		politica.ID, politica.InstituicaoID, ano, turmaID, alunoID, status,
	); err != nil {
		return fmt.Errorf("falha ao persistir resultado geral acadêmico: %w", err)
	}
	return nil
}

func buscarPoliticaPorIDTx(
	ctx context.Context,
	tx *sqlx.Tx,
	id uuid.UUID,
	bloquear bool,
) (politicaAvaliacaoRow, error) {
	query := selectPoliticaAvaliacao + " WHERE p.id = $1"
	if bloquear {
		query += " FOR UPDATE OF p"
	}
	var row politicaAvaliacaoRow
	if err := tx.GetContext(ctx, &row, query, id); err != nil {
		return politicaAvaliacaoRow{}, fmt.Errorf("falha ao buscar política %s: %w", id, err)
	}
	return row, nil
}

func buscarPoliticaAtivaTx(
	ctx context.Context,
	tx *sqlx.Tx,
	instituicaoID uuid.UUID,
	ano int,
	bloquear bool,
) (politicaAvaliacaoRow, error) {
	query := selectPoliticaAvaliacao + `
		WHERE p.instituicao_id = $1 AND p.ano_letivo = $2 AND p.status = $3`
	if bloquear {
		query += " FOR UPDATE OF p"
	}
	var row politicaAvaliacaoRow
	if err := tx.GetContext(ctx, &row, query, instituicaoID, ano, model.StatusPoliticaAtiva); err != nil {
		return politicaAvaliacaoRow{}, fmt.Errorf("falha ao buscar política ativa: %w", err)
	}
	return row, nil
}

func int64Opcional(value sql.NullInt64) *int {
	if !value.Valid {
		return nil
	}
	result := int(value.Int64)
	return &result
}

func recalcularResultadosProfessorPermitidosTx(
	ctx context.Context,
	tx *sqlx.Tx,
	turmaID, alunoID, periodoID uuid.UUID,
) error {
	var ano int
	if err := tx.GetContext(ctx, &ano, `
		SELECT ano_letivo FROM periodo_letivo WHERE id = $1`, periodoID,
	); err != nil {
		return fmt.Errorf("falha ao buscar ano do período da chamada: %w", err)
	}
	var disciplinas []uuid.UUID
	if err := tx.SelectContext(ctx, &disciplinas, `
		SELECT DISTINCT av.disciplina_id
		FROM avaliacao AS av
		WHERE av.turma_id = $1 AND av.periodo_letivo_id = $2`,
		turmaID, periodoID,
	); err != nil {
		return fmt.Errorf("falha ao listar disciplinas para recálculo de frequência: %w", err)
	}
	for _, disciplinaID := range disciplinas {
		if err := atualizarResultadoAcademicoTx(ctx, tx, turmaID, alunoID, disciplinaID, ano); err != nil {
			return err
		}
	}
	return nil
}
