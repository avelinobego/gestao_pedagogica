package domain

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/avelinobego/gestao_pedagogica/model"
	"github.com/google/uuid"
)

var (
	ErrMatriculaNaoAtivavel             = errors.New("somente matrículas canceladas ou trancadas podem ser ativadas")
	ErrAlunoMatriculaInativo            = errors.New("somente alunos ativos podem ser matriculados")
	ErrTurmaMatriculaInativa            = errors.New("somente turmas ativas podem receber matrículas")
	ErrInstituicaoMatriculaIncompativel = errors.New("aluno e turma devem pertencer à mesma instituição")
	ErrMatriculaDuplicada               = errors.New("aluno já possui matrícula nesta turma")
	ErrNumeroMatriculaDuplicado         = errors.New("já existe matrícula com este número nesta turma")
	ErrMatriculaDataFutura              = errors.New("matrícula com data futura não pode ser concluída")
)

func ValidarMatricula(matricula model.Matricula) error {
	if matricula.AlunoID == uuid.Nil {
		return errors.New("aluno da matrícula é obrigatório")
	}
	if matricula.TurmaID == uuid.Nil {
		return errors.New("turma da matrícula é obrigatória")
	}
	if strings.TrimSpace(matricula.Numero) == "" {
		return errors.New("número da matrícula é obrigatório")
	}
	if utf8.RuneCountInString(matricula.Numero) > 30 {
		return errors.New("número da matrícula não pode exceder 30 caracteres")
	}
	if matricula.DataMatricula.IsZero() {
		return errors.New("data da matrícula é obrigatória")
	}
	if matricula.DataConclusao != nil &&
		dataSemHorario(*matricula.DataConclusao).Before(dataSemHorario(matricula.DataMatricula)) {
		return errors.New("data de conclusão não pode ser anterior à data da matrícula")
	}
	if !statusMatriculaValido(matricula.Status) {
		return errors.New("status da matrícula é inválido")
	}
	return nil
}

func AtivarMatricula(statusAtual model.StatusMatricula) (model.StatusMatricula, error) {
	if err := TransicionarMatricula(statusAtual, model.StatusMatriculaAtiva); err != nil {
		return "", ErrMatriculaNaoAtivavel
	}
	return model.StatusMatriculaAtiva, nil
}

func ValidarElegibilidadeMatricula(aluno model.Aluno, turma model.Turma) error {
	if aluno.Status != model.StatusAlunoAtivo {
		return ErrAlunoMatriculaInativo
	}
	if turma.Status != model.StatusTurmaAtiva {
		return ErrTurmaMatriculaInativa
	}
	if aluno.InstituicaoID != turma.InstituicaoID {
		return ErrInstituicaoMatriculaIncompativel
	}
	return nil
}

func statusMatriculaValido(status model.StatusMatricula) bool {
	switch status {
	case model.StatusMatriculaAtiva,
		model.StatusMatriculaConcluida,
		model.StatusMatriculaCancelada,
		model.StatusMatriculaTrancada:
		return true
	default:
		return false
	}
}

func dataSemHorario(data time.Time) time.Time {
	return time.Date(data.Year(), data.Month(), data.Day(), 0, 0, 0, 0, time.UTC)
}
