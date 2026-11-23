package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/avelinobego/gestao_pedagogica/domain"
	"github.com/avelinobego/gestao_pedagogica/model"
	"github.com/avelinobego/gestao_pedagogica/shared/plataforma"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

const selectAluno = `
	SELECT id, instituicao_id, nome, nome_social, COALESCE(cpf, '') AS cpf,
		rg, data_nascimento, email, telefone, endereco, cidade, uf, status,
		criado_em, atualizado_em
	FROM aluno`

const selectResponsavel = `
	SELECT id, nome, COALESCE(cpf, '') AS cpf, email, telefone, endereco, criado_em
	FROM responsavel`

const selectMatricula = `
	SELECT id, aluno_id, turma_id, numero, data_matricula, data_conclusao, status,
		observacao, criado_em, atualizado_em
	FROM matricula`

const selectMatriculasComNomes = `
	SELECT m.id, m.aluno_id, a.nome AS aluno_nome, m.turma_id, t.nome AS turma_nome,
		m.numero, m.data_matricula, m.data_conclusao, m.status, m.observacao,
		m.criado_em, m.atualizado_em
	FROM matricula AS m
	JOIN aluno AS a ON a.id = m.aluno_id
	JOIN turma AS t ON t.id = m.turma_id`

const selectTurma = `
	SELECT id, instituicao_id, curso_id, etapa_id, nome, codigo, ano_letivo,
		turno, status, criado_em
	FROM turma`

func obterDB(ctx context.Context) (*sqlx.DB, error) {
	conn, err := plataforma.GetDB(ctx)
	if err != nil {
		return nil, fmt.Errorf("falha ao obter conexão com o banco: %w", err)
	}
	return conn, nil
}

func verificarLinhasAfetadasTx(result sql.Result, err error, entidade string) error {
	if err != nil {
		return fmt.Errorf("falha ao persistir %s: %w", entidade, err)
	}
	afetadas, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("falha ao verificar persistência de %s: %w", entidade, err)
	}
	if afetadas == 0 {
		return fmt.Errorf("%s: %w", entidade, sql.ErrNoRows)
	}
	return nil
}

func ListarTodosAlunos(ctx context.Context) ([]model.Aluno, error) {
	conn, err := obterDB(ctx)
	if err != nil {
		return nil, err
	}
	alunos := make([]model.Aluno, 0)
	if err := conn.SelectContext(ctx, &alunos, selectAluno+" ORDER BY nome ASC"); err != nil {
		return nil, fmt.Errorf("falha ao listar alunos: %w", err)
	}
	return alunos, nil
}

func ListarAlunosElegiveisMatricula(ctx context.Context) ([]model.Aluno, error) {
	conn, err := obterDB(ctx)
	if err != nil {
		return nil, err
	}
	alunos := make([]model.Aluno, 0)
	if err := conn.SelectContext(ctx, &alunos,
		selectAluno+" WHERE status = $1 ORDER BY nome ASC", model.StatusAlunoAtivo,
	); err != nil {
		return nil, fmt.Errorf("falha ao listar alunos elegíveis para matrícula: %w", err)
	}
	return alunos, nil
}

func BuscarAluno(ctx context.Context, id uuid.UUID) (model.Aluno, error) {
	conn, err := obterDB(ctx)
	if err != nil {
		return model.Aluno{}, err
	}
	var aluno model.Aluno
	if err := conn.GetContext(ctx, &aluno, selectAluno+" WHERE id = $1", id); err != nil {
		return model.Aluno{}, fmt.Errorf("falha ao buscar aluno %s: %w", id, err)
	}
	return aluno, nil
}

func CriarAluno(aluno *model.Aluno) plataforma.Handler {
	return func(tx *sqlx.Tx, ctx context.Context) error {
		if aluno == nil {
			return errors.New("aluno não pode ser nil")
		}
		if aluno.Status == "" {
			aluno.Status = model.StatusAlunoAtivo
		}
		if err := domain.ValidarAluno(*aluno); err != nil {
			return fmt.Errorf("aluno inválido: %w", err)
		}
		err := tx.QueryRowxContext(ctx, `
			INSERT INTO aluno (
				id, instituicao_id, nome, nome_social, cpf, rg, data_nascimento,
				email, telefone, endereco, cidade, uf, status
			) VALUES (
				COALESCE(NULLIF($1, '00000000-0000-0000-0000-000000000000'::uuid), uuid_generate_v4()),
				$2, $3, $4, NULLIF($5, ''), $6, $7, $8, $9, $10, $11, $12, $13
			)
			RETURNING id, criado_em, atualizado_em`,
			aluno.ID, aluno.InstituicaoID, aluno.Nome, aluno.NomeSocial, aluno.CPF,
			aluno.RG, aluno.DataNascimento, aluno.Email, aluno.Telefone, aluno.Endereco,
			aluno.Cidade, aluno.UF, aluno.Status,
		).Scan(&aluno.ID, &aluno.CriadoEm, &aluno.AtualizadoEm)
		if err != nil {
			return fmt.Errorf("falha ao criar aluno: %w", err)
		}
		return nil
	}
}

func AtualizarAluno(aluno model.Aluno) plataforma.Handler {
	return func(tx *sqlx.Tx, ctx context.Context) error {
		if aluno.ID == uuid.Nil {
			return errors.New("identificador do aluno é obrigatório")
		}
		if err := domain.ValidarAluno(aluno); err != nil {
			return fmt.Errorf("aluno inválido: %w", err)
		}
		var alunoID uuid.UUID
		if err := tx.GetContext(ctx, &alunoID, `
			SELECT id FROM aluno WHERE id = $1 FOR UPDATE`, aluno.ID,
		); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return fmt.Errorf("aluno %s: %w", aluno.ID, sql.ErrNoRows)
			}
			return fmt.Errorf("falha ao consultar aluno %s para atualização: %w", aluno.ID, err)
		}
		if err := validarMatriculasAtivasAluno(ctx, tx, aluno.ID, aluno.Status, aluno.InstituicaoID); err != nil {
			return err
		}
		result, err := tx.ExecContext(ctx, `
			UPDATE aluno
			SET instituicao_id = $2, nome = $3, nome_social = $4, cpf = NULLIF($5, ''),
				rg = $6, data_nascimento = $7, email = $8, telefone = $9, endereco = $10,
				cidade = $11, uf = $12, status = $13, atualizado_em = CURRENT_TIMESTAMP
			WHERE id = $1`,
			aluno.ID, aluno.InstituicaoID, aluno.Nome, aluno.NomeSocial, aluno.CPF,
			aluno.RG, aluno.DataNascimento, aluno.Email, aluno.Telefone, aluno.Endereco,
			aluno.Cidade, aluno.UF, aluno.Status,
		)
		return verificarLinhasAfetadasTx(result, err, "aluno")
	}
}

func InativarAluno(id uuid.UUID) plataforma.Handler {
	return func(tx *sqlx.Tx, ctx context.Context) error {
		var alunoID uuid.UUID
		if err := tx.GetContext(ctx, &alunoID, `
			SELECT id FROM aluno WHERE id = $1 FOR UPDATE`, id,
		); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return fmt.Errorf("aluno %s: %w", id, sql.ErrNoRows)
			}
			return fmt.Errorf("falha ao consultar aluno %s para inativação: %w", id, err)
		}
		if err := validarMatriculasAtivasAluno(
			ctx, tx, id, model.StatusAlunoInativo, uuid.Nil,
		); err != nil {
			return err
		}
		result, err := tx.ExecContext(ctx, `
			UPDATE aluno SET status = $2, atualizado_em = CURRENT_TIMESTAMP WHERE id = $1`,
			id, model.StatusAlunoInativo,
		)
		return verificarLinhasAfetadasTx(result, err, "aluno")
	}
}

func validarMatriculasAtivasAluno(
	ctx context.Context,
	tx *sqlx.Tx,
	alunoID uuid.UUID,
	status model.StatusAluno,
	instituicaoID uuid.UUID,
) error {
	var possuiMatriculasAtivas bool
	if err := tx.GetContext(ctx, &possuiMatriculasAtivas, `
		SELECT EXISTS (
			SELECT 1 FROM matricula
			WHERE aluno_id = $1 AND status = $2
		)`, alunoID, model.StatusMatriculaAtiva,
	); err != nil {
		return fmt.Errorf("falha ao verificar matrículas ativas do aluno %s: %w", alunoID, err)
	}
	if !possuiMatriculasAtivas {
		return nil
	}
	if status != model.StatusAlunoAtivo {
		return fmt.Errorf("aluno %s: %w", alunoID, domain.ErrAlunoComMatriculasAtivas)
	}
	if instituicaoID != uuid.Nil {
		var turmaIncompativel bool
		if err := tx.GetContext(ctx, &turmaIncompativel, `
			SELECT EXISTS (
				SELECT 1
				FROM matricula AS m
				JOIN turma AS t ON t.id = m.turma_id
				WHERE m.aluno_id = $1 AND m.status = $2
					AND t.instituicao_id <> $3
			)`, alunoID, model.StatusMatriculaAtiva, instituicaoID,
		); err != nil {
			return fmt.Errorf("falha ao verificar instituição das matrículas ativas do aluno %s: %w", alunoID, err)
		}
		if turmaIncompativel {
			return fmt.Errorf("aluno %s: %w", alunoID, domain.ErrInstituicaoMatriculaIncompativel)
		}
	}
	return nil
}

func ListarTodosResponsaveis(ctx context.Context) ([]model.Responsavel, error) {
	conn, err := obterDB(ctx)
	if err != nil {
		return nil, err
	}
	responsaveis := make([]model.Responsavel, 0)
	if err := conn.SelectContext(ctx, &responsaveis, selectResponsavel+" ORDER BY nome ASC"); err != nil {
		return nil, fmt.Errorf("falha ao listar responsáveis: %w", err)
	}
	return responsaveis, nil
}

func BuscarResponsavel(ctx context.Context, id uuid.UUID) (model.Responsavel, error) {
	conn, err := obterDB(ctx)
	if err != nil {
		return model.Responsavel{}, err
	}
	var responsavel model.Responsavel
	if err := conn.GetContext(ctx, &responsavel, selectResponsavel+" WHERE id = $1", id); err != nil {
		return model.Responsavel{}, fmt.Errorf("falha ao buscar responsável %s: %w", id, err)
	}
	return responsavel, nil
}

func CriarResponsavel(responsavel *model.Responsavel) plataforma.Handler {
	return func(tx *sqlx.Tx, ctx context.Context) error {
		if responsavel == nil {
			return errors.New("responsável não pode ser nil")
		}
		if err := domain.ValidarResponsavel(*responsavel); err != nil {
			return fmt.Errorf("responsável inválido: %w", err)
		}
		err := tx.QueryRowxContext(ctx, `
			INSERT INTO responsavel (id, nome, cpf, email, telefone, endereco)
			VALUES (
				COALESCE(NULLIF($1, '00000000-0000-0000-0000-000000000000'::uuid), uuid_generate_v4()),
				$2, NULLIF($3, ''), $4, $5, $6
			)
			RETURNING id, criado_em`,
			responsavel.ID, responsavel.Nome, responsavel.CPF, responsavel.Email,
			responsavel.Telefone, responsavel.Endereco,
		).Scan(&responsavel.ID, &responsavel.CriadoEm)
		if err != nil {
			return fmt.Errorf("falha ao criar responsável: %w", err)
		}
		return nil
	}
}

func AtualizarResponsavel(responsavel model.Responsavel) plataforma.Handler {
	return func(tx *sqlx.Tx, ctx context.Context) error {
		if err := domain.ValidarResponsavel(responsavel); err != nil {
			return fmt.Errorf("responsável inválido: %w", err)
		}
		result, err := tx.ExecContext(ctx, `
			UPDATE responsavel
			SET nome = $2, cpf = NULLIF($3, ''), email = $4, telefone = $5, endereco = $6
			WHERE id = $1`,
			responsavel.ID, responsavel.Nome, responsavel.CPF, responsavel.Email,
			responsavel.Telefone, responsavel.Endereco,
		)
		return verificarLinhasAfetadasTx(result, err, "responsável")
	}
}

func ExcluirResponsavel(id uuid.UUID) plataforma.Handler {
	return func(tx *sqlx.Tx, ctx context.Context) error {
		result, err := tx.ExecContext(ctx, `
			DELETE FROM responsavel AS r
			WHERE r.id = $1
				AND NOT EXISTS (
					SELECT 1 FROM aluno_responsavel AS ar WHERE ar.responsavel_id = r.id
				)`, id)
		if err != nil {
			return fmt.Errorf("falha ao excluir responsável %s: %w", id, err)
		}
		afetadas, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("falha ao verificar exclusão do responsável %s: %w", id, err)
		}
		if afetadas > 0 {
			return nil
		}
		var existe bool
		if err := tx.GetContext(ctx, &existe, "SELECT EXISTS (SELECT 1 FROM responsavel WHERE id = $1)", id); err != nil {
			return fmt.Errorf("falha ao verificar responsável %s: %w", id, err)
		}
		if !existe {
			return fmt.Errorf("responsável %s: %w", id, sql.ErrNoRows)
		}
		return fmt.Errorf("responsável %s não pode ser excluído: %w", id, domain.ErrResponsavelComVinculos)
	}
}

func ListarVinculosPorAluno(ctx context.Context, alunoID uuid.UUID) ([]model.AlunoResponsavel, error) {
	conn, err := obterDB(ctx)
	if err != nil {
		return nil, err
	}
	vinculos := make([]model.AlunoResponsavel, 0)
	if err := conn.SelectContext(ctx, &vinculos, `
		SELECT aluno_id, responsavel_id, parentesco, principal
		FROM aluno_responsavel WHERE aluno_id = $1
		ORDER BY principal DESC, parentesco ASC`, alunoID); err != nil {
		return nil, fmt.Errorf("falha ao listar vínculos do aluno %s: %w", alunoID, err)
	}
	return vinculos, nil
}

func BuscarVinculoAlunoResponsavel(ctx context.Context, alunoID, responsavelID uuid.UUID) (model.AlunoResponsavel, error) {
	conn, err := obterDB(ctx)
	if err != nil {
		return model.AlunoResponsavel{}, err
	}
	var vinculo model.AlunoResponsavel
	if err := conn.GetContext(ctx, &vinculo, `
		SELECT aluno_id, responsavel_id, parentesco, principal
		FROM aluno_responsavel
		WHERE aluno_id = $1 AND responsavel_id = $2`,
		alunoID, responsavelID,
	); err != nil {
		return model.AlunoResponsavel{}, fmt.Errorf(
			"falha ao buscar vínculo do aluno %s com responsável %s: %w",
			alunoID, responsavelID, err,
		)
	}
	return vinculo, nil
}

func CriarVinculoAlunoResponsavel(vinculo model.AlunoResponsavel) plataforma.Handler {
	return func(tx *sqlx.Tx, ctx context.Context) error {
		if err := domain.ValidarVinculoAlunoResponsavel(vinculo); err != nil {
			return fmt.Errorf("vínculo aluno-responsável inválido: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO aluno_responsavel (aluno_id, responsavel_id, parentesco, principal)
			VALUES ($1, $2, $3, $4)`,
			vinculo.AlunoID, vinculo.ResponsavelID, vinculo.Parentesco, vinculo.Principal,
		); err != nil {
			return fmt.Errorf("falha ao criar vínculo aluno-responsável: %w", err)
		}
		return nil
	}
}

func AtualizarVinculoAlunoResponsavel(vinculo model.AlunoResponsavel) plataforma.Handler {
	return func(tx *sqlx.Tx, ctx context.Context) error {
		if err := domain.ValidarVinculoAlunoResponsavel(vinculo); err != nil {
			return fmt.Errorf("vínculo aluno-responsável inválido: %w", err)
		}
		result, err := tx.ExecContext(ctx, `
			UPDATE aluno_responsavel SET parentesco = $3, principal = $4
			WHERE aluno_id = $1 AND responsavel_id = $2`,
			vinculo.AlunoID, vinculo.ResponsavelID, vinculo.Parentesco, vinculo.Principal,
		)
		return verificarLinhasAfetadasTx(result, err, "vínculo aluno-responsável")
	}
}

func ExcluirVinculoAlunoResponsavel(alunoID, responsavelID uuid.UUID) plataforma.Handler {
	return func(tx *sqlx.Tx, ctx context.Context) error {
		result, err := tx.ExecContext(ctx, `
			DELETE FROM aluno_responsavel WHERE aluno_id = $1 AND responsavel_id = $2`,
			alunoID, responsavelID,
		)
		return verificarLinhasAfetadasTx(result, err, "vínculo aluno-responsável")
	}
}

func ListarTodasMatriculas(ctx context.Context) ([]model.Matricula, error) {
	conn, err := obterDB(ctx)
	if err != nil {
		return nil, err
	}
	matriculas := make([]model.Matricula, 0)
	if err := conn.SelectContext(ctx, &matriculas, selectMatriculasComNomes+" ORDER BY m.data_matricula DESC, m.numero ASC"); err != nil {
		return nil, fmt.Errorf("falha ao listar matrículas: %w", err)
	}
	return matriculas, nil
}

func ListarTodasTurmas(ctx context.Context) ([]model.Turma, error) {
	db, err := obterDB(ctx)
	if err != nil {
		return nil, err
	}
	turmas := make([]model.Turma, 0)
	if err := db.SelectContext(ctx, &turmas, selectTurma+" ORDER BY ano_letivo DESC, nome ASC"); err != nil {
		return nil, fmt.Errorf("falha ao listar turmas: %w", err)
	}
	return turmas, nil
}

func ListarTurmasElegiveisMatricula(ctx context.Context) ([]model.Turma, error) {
	db, err := obterDB(ctx)
	if err != nil {
		return nil, err
	}
	turmas := make([]model.Turma, 0)
	if err := db.SelectContext(ctx, &turmas,
		selectTurma+" WHERE status = $1 ORDER BY ano_letivo DESC, nome ASC",
		model.StatusTurmaAtiva,
	); err != nil {
		return nil, fmt.Errorf("falha ao listar turmas elegíveis para matrícula: %w", err)
	}
	return turmas, nil
}

func ListarMatriculasPorAluno(ctx context.Context, alunoID uuid.UUID) ([]model.Matricula, error) {
	conn, err := obterDB(ctx)
	if err != nil {
		return nil, err
	}
	matriculas := make([]model.Matricula, 0)
	if err := conn.SelectContext(ctx, &matriculas, selectMatriculasComNomes+" WHERE m.aluno_id = $1 ORDER BY m.data_matricula DESC, m.numero ASC", alunoID); err != nil {
		return nil, fmt.Errorf("falha ao listar matrículas do aluno %s: %w", alunoID, err)
	}
	return matriculas, nil
}

func BuscarMatricula(ctx context.Context, id uuid.UUID) (model.Matricula, error) {
	conn, err := obterDB(ctx)
	if err != nil {
		return model.Matricula{}, err
	}
	var matricula model.Matricula
	if err := conn.GetContext(ctx, &matricula, selectMatriculasComNomes+" WHERE m.id = $1", id); err != nil {
		return model.Matricula{}, fmt.Errorf("falha ao buscar matrícula %s: %w", id, err)
	}
	return matricula, nil
}

func CriarMatricula(matricula *model.Matricula) plataforma.Handler {
	return func(tx *sqlx.Tx, ctx context.Context) error {
		if matricula == nil {
			return errors.New("matrícula não pode ser nil")
		}
		if matricula.Status == "" {
			matricula.Status = model.StatusMatriculaAtiva
		}
		if err := domain.ValidarMatricula(*matricula); err != nil {
			return fmt.Errorf("matrícula inválida: %w", err)
		}
		if err := validarElegibilidadeMatricula(ctx, tx, *matricula, uuid.Nil); err != nil {
			return err
		}
		err := tx.QueryRowxContext(ctx, `
			INSERT INTO matricula (
				id, aluno_id, turma_id, numero, data_matricula, data_conclusao, status, observacao
			) VALUES (
				COALESCE(NULLIF($1, '00000000-0000-0000-0000-000000000000'::uuid), uuid_generate_v4()),
				$2, $3, $4, $5, $6, $7, $8
			)
			RETURNING id, criado_em, atualizado_em`,
			matricula.ID, matricula.AlunoID, matricula.TurmaID, matricula.Numero,
			matricula.DataMatricula, matricula.DataConclusao, matricula.Status,
			matricula.Observacao,
		).Scan(&matricula.ID, &matricula.CriadoEm, &matricula.AtualizadoEm)
		if err != nil {
			if erroClassificado := classificarErroUnicidadeMatricula(err); erroClassificado != err {
				return fmt.Errorf("falha ao criar matrícula: %w", erroClassificado)
			}
			return fmt.Errorf("falha ao criar matrícula: %w", err)
		}
		return nil
	}
}

func validarElegibilidadeMatricula(
	ctx context.Context,
	tx *sqlx.Tx,
	matricula model.Matricula,
	ignorarMatriculaID uuid.UUID,
) error {
	var aluno model.Aluno
	if err := tx.GetContext(ctx, &aluno, `
		SELECT instituicao_id, status
		FROM aluno
		WHERE id = $1
		FOR UPDATE`, matricula.AlunoID,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("aluno da matrícula %s: %w", matricula.AlunoID, err)
		}
		return fmt.Errorf("falha ao consultar aluno da matrícula %s: %w", matricula.AlunoID, err)
	}

	var turma model.Turma
	if err := tx.GetContext(ctx, &turma, `
		SELECT instituicao_id, status
		FROM turma
		WHERE id = $1
		FOR SHARE`, matricula.TurmaID,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("turma da matrícula %s: %w", matricula.TurmaID, err)
		}
		return fmt.Errorf("falha ao consultar turma da matrícula %s: %w", matricula.TurmaID, err)
	}

	if err := domain.ValidarElegibilidadeMatricula(aluno, turma); err != nil {
		return fmt.Errorf("matrícula inelegível: %w", err)
	}

	var matriculaDuplicada bool
	consultaDuplicidade := `
		SELECT EXISTS (
			SELECT 1 FROM matricula WHERE aluno_id = $1 AND turma_id = $2
		)`
	parametrosDuplicidade := []any{matricula.AlunoID, matricula.TurmaID}
	if ignorarMatriculaID != uuid.Nil {
		consultaDuplicidade = `
			SELECT EXISTS (
				SELECT 1 FROM matricula
				WHERE aluno_id = $1 AND turma_id = $2 AND id <> $3
			)`
		parametrosDuplicidade = append(parametrosDuplicidade, ignorarMatriculaID)
	}
	if err := tx.GetContext(ctx, &matriculaDuplicada, consultaDuplicidade, parametrosDuplicidade...); err != nil {
		return fmt.Errorf("falha ao verificar matrícula existente: %w", err)
	}
	if matriculaDuplicada {
		return fmt.Errorf("aluno %s já está vinculado à turma %s: %w",
			matricula.AlunoID, matricula.TurmaID, domain.ErrMatriculaDuplicada)
	}

	var numeroDuplicado bool
	consultaNumero := `
		SELECT EXISTS (
			SELECT 1 FROM matricula WHERE turma_id = $1 AND numero = $2
		)`
	parametrosNumero := []any{matricula.TurmaID, matricula.Numero}
	if ignorarMatriculaID != uuid.Nil {
		consultaNumero = `
			SELECT EXISTS (
				SELECT 1 FROM matricula
				WHERE turma_id = $1 AND numero = $2 AND id <> $3
			)`
		parametrosNumero = append(parametrosNumero, ignorarMatriculaID)
	}
	if err := tx.GetContext(ctx, &numeroDuplicado, consultaNumero, parametrosNumero...); err != nil {
		return fmt.Errorf("falha ao verificar número de matrícula existente: %w", err)
	}
	if numeroDuplicado {
		return fmt.Errorf("número %q já está em uso na turma %s: %w",
			matricula.Numero, matricula.TurmaID, domain.ErrNumeroMatriculaDuplicado)
	}
	return nil
}

func classificarErroUnicidadeMatricula(err error) error {
	var erroPostgres *pq.Error
	if !errors.As(err, &erroPostgres) || erroPostgres.Code != "23505" {
		return err
	}
	switch erroPostgres.Constraint {
	case "matricula_aluno_id_turma_id_key":
		return domain.ErrMatriculaDuplicada
	case "matricula_turma_id_numero_key":
		return domain.ErrNumeroMatriculaDuplicado
	default:
		return err
	}
}

func AtualizarMatricula(matricula model.Matricula) plataforma.Handler {
	return func(tx *sqlx.Tx, ctx context.Context) error {
		if matricula.ID == uuid.Nil {
			return errors.New("identificador da matrícula é obrigatório")
		}
		if err := domain.ValidarMatricula(matricula); err != nil {
			return fmt.Errorf("matrícula inválida: %w", err)
		}
		var statusAtual model.StatusMatricula
		if err := tx.GetContext(ctx, &statusAtual,
			"SELECT status FROM matricula WHERE id = $1 FOR UPDATE", matricula.ID,
		); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return fmt.Errorf("matrícula %s: %w", matricula.ID, sql.ErrNoRows)
			}
			return fmt.Errorf("falha ao consultar matrícula %s para atualização: %w", matricula.ID, err)
		}
		if statusAtual != matricula.Status {
			return fmt.Errorf("o status da matrícula deve ser alterado por uma transição: %w",
				domain.ErrTransicaoMatriculaInvalida)
		}
		if statusAtual == model.StatusMatriculaAtiva {
			if err := validarElegibilidadeMatricula(ctx, tx, matricula, matricula.ID); err != nil {
				return err
			}
		}
		result, err := tx.ExecContext(ctx, `
			UPDATE matricula
			SET aluno_id = $2, turma_id = $3, numero = $4, data_matricula = $5,
				data_conclusao = $6, status = $7, observacao = $8,
				atualizado_em = CURRENT_TIMESTAMP
			WHERE id = $1`,
			matricula.ID, matricula.AlunoID, matricula.TurmaID, matricula.Numero,
			matricula.DataMatricula, matricula.DataConclusao, matricula.Status,
			matricula.Observacao,
		)
		if erroClassificado := classificarErroUnicidadeMatricula(err); erroClassificado != err {
			return fmt.Errorf("falha ao atualizar matrícula: %w", erroClassificado)
		}
		return verificarLinhasAfetadasTx(result, err, "matrícula")
	}
}

func CancelarMatricula(id uuid.UUID) plataforma.Handler {
	return AlterarStatusMatricula(id, model.StatusMatriculaCancelada)
}

func TrancarMatricula(id uuid.UUID) plataforma.Handler {
	return AlterarStatusMatricula(id, model.StatusMatriculaTrancada)
}

func ConcluirMatricula(id uuid.UUID) plataforma.Handler {
	return AlterarStatusMatricula(id, model.StatusMatriculaConcluida)
}

func AlterarStatusMatricula(id uuid.UUID, novoStatus model.StatusMatricula) plataforma.Handler {
	return func(tx *sqlx.Tx, ctx context.Context) error {
		if id == uuid.Nil {
			return errors.New("identificador da matrícula é obrigatório")
		}
		var matricula model.Matricula
		var dataFutura bool
		if err := tx.GetContext(ctx, &matricula, `
			SELECT id, aluno_id, turma_id, numero, status
			FROM matricula WHERE id = $1 FOR UPDATE`, id,
		); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return fmt.Errorf("matrícula %s: %w", id, sql.ErrNoRows)
			}
			return fmt.Errorf("falha ao consultar matrícula %s para alteração de status: %w", id, err)
		}
		if err := tx.GetContext(ctx, &dataFutura, `
			SELECT data_matricula > CURRENT_DATE
			FROM matricula WHERE id = $1`, id,
		); err != nil {
			return fmt.Errorf("falha ao verificar data da matrícula %s: %w", id, err)
		}
		if novoStatus == model.StatusMatriculaConcluida && dataFutura {
			return fmt.Errorf("matrícula %s: %w", id, domain.ErrMatriculaDataFutura)
		}
		if err := domain.TransicionarMatricula(matricula.Status, novoStatus); err != nil {
			if novoStatus == model.StatusMatriculaAtiva {
				return fmt.Errorf("falha ao ativar matrícula %s: %w", id, domain.ErrMatriculaNaoAtivavel)
			}
			return fmt.Errorf("não foi possível alterar status da matrícula %s: %w", id, err)
		}
		if novoStatus == model.StatusMatriculaAtiva {
			if err := validarElegibilidadeMatricula(ctx, tx, matricula, id); err != nil {
				return err
			}
		}
		var (
			result sql.Result
			err    error
		)
		if novoStatus == model.StatusMatriculaConcluida {
			result, err = tx.ExecContext(ctx, `
				UPDATE matricula
				SET status = $2, data_conclusao = COALESCE(data_conclusao, CURRENT_DATE),
					atualizado_em = CURRENT_TIMESTAMP
				WHERE id = $1`,
				id, novoStatus,
			)
		} else {
			result, err = tx.ExecContext(ctx, `
				UPDATE matricula
				SET status = $2, atualizado_em = CURRENT_TIMESTAMP
				WHERE id = $1`,
				id, novoStatus,
			)
		}
		return verificarLinhasAfetadasTx(result, err, "matrícula")
	}
}

func AtivarMatricula(id uuid.UUID) plataforma.Handler {
	return AlterarStatusMatricula(id, model.StatusMatriculaAtiva)
}
