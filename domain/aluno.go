package domain

import (
	"errors"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/avelinobego/gestao_pedagogica/model"
	"github.com/google/uuid"
)

var (
	ErrAlunoComMatriculasAtivas   = errors.New("aluno possui matrículas ativas")
	ErrTransicaoMatriculaInvalida = errors.New("transição de status da matrícula inválida")
	ErrResponsavelComVinculos     = errors.New("responsável possui vínculos com alunos")
)

func ValidarAluno(aluno model.Aluno) error {
	if aluno.InstituicaoID == uuid.Nil {
		return errors.New("instituição do aluno é obrigatória")
	}
	if err := validarTexto("nome do aluno", aluno.Nome, 150); err != nil {
		return err
	}
	if utf8.RuneCountInString(aluno.NomeSocial) > 150 {
		return errors.New("nome social deve ter até 150 caracteres")
	}
	if len(aluno.CPF) > 11 || !somenteDigitos(aluno.CPF) {
		return errors.New("CPF do aluno deve conter até 11 dígitos")
	}
	if len([]rune(aluno.RG)) > 30 {
		return errors.New("RG do aluno deve ter até 30 caracteres")
	}
	if aluno.DataNascimento.IsZero() {
		return errors.New("data de nascimento do aluno é obrigatória")
	}
	if dataSemHorario(aluno.DataNascimento).After(dataSemHorario(time.Now())) {
		return errors.New("data de nascimento do aluno não pode ser futura")
	}
	if err := validarEmailOpcional("e-mail do aluno", aluno.Email, 150); err != nil {
		return err
	}
	if len([]rune(aluno.Telefone)) > 30 || len([]rune(aluno.Endereco)) > 255 ||
		len([]rune(aluno.Cidade)) > 100 {
		return errors.New("telefone ou endereço do aluno excede o tamanho permitido")
	}
	if len(aluno.UF) != 0 && !ufValida(aluno.UF) {
		return errors.New("UF do aluno deve conter duas letras maiúsculas")
	}
	switch aluno.Status {
	case model.StatusAlunoAtivo, model.StatusAlunoInativo:
	default:
		return errors.New("status do aluno é inválido")
	}
	return nil
}

func ValidarResponsavel(responsavel model.Responsavel) error {
	if err := validarTexto("nome do responsável", responsavel.Nome, 150); err != nil {
		return err
	}
	if len(responsavel.CPF) > 11 || !somenteDigitos(responsavel.CPF) {
		return errors.New("CPF do responsável deve conter até 11 dígitos")
	}
	if err := validarEmailOpcional("e-mail do responsável", responsavel.Email, 150); err != nil {
		return err
	}
	if len([]rune(responsavel.Telefone)) > 30 || len([]rune(responsavel.Endereco)) > 255 {
		return errors.New("telefone ou endereço do responsável excede o tamanho permitido")
	}
	return nil
}

func ValidarVinculoAlunoResponsavel(vinculo model.AlunoResponsavel) error {
	if vinculo.AlunoID == uuid.Nil {
		return errors.New("aluno do vínculo é obrigatório")
	}
	if vinculo.ResponsavelID == uuid.Nil {
		return errors.New("responsável do vínculo é obrigatório")
	}
	if err := validarTexto("parentesco", vinculo.Parentesco, 50); err != nil {
		return err
	}
	return nil
}

func TransicionarMatricula(statusAtual, novoStatus model.StatusMatricula) error {
	switch statusAtual {
	case model.StatusMatriculaAtiva:
		switch novoStatus {
		case model.StatusMatriculaCancelada, model.StatusMatriculaTrancada, model.StatusMatriculaConcluida:
			return nil
		}
	case model.StatusMatriculaCancelada, model.StatusMatriculaTrancada:
		if novoStatus == model.StatusMatriculaAtiva {
			return nil
		}
	}
	return ErrTransicaoMatriculaInvalida
}

func validarEmailOpcional(campo, valor string, max int) error {
	if utf8.RuneCountInString(valor) > max {
		return errors.New(campo + " excede o tamanho permitido")
	}
	if strings.TrimSpace(valor) == "" {
		return nil
	}
	endereco, err := mail.ParseAddress(valor)
	if err != nil || endereco.Address != valor {
		return errors.New(campo + " inválido")
	}
	return nil
}
