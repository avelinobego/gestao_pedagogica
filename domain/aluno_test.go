package domain

import (
	"errors"
	"testing"
	"time"

	"github.com/avelinobego/gestao_pedagogica/model"
	"github.com/google/uuid"
)

func TestValidarAluno(t *testing.T) {
	alunoValido := model.Aluno{
		InstituicaoID: uuid.New(),
		Nome:          "Aluna Exemplo",
		CPF:           "12345678901",
		DataNascimento: time.Date(2014, time.May, 12, 0, 0, 0, 0,
			time.UTC),
		Email:  "aluna@example.com",
		UF:     "SP",
		Status: model.StatusAlunoAtivo,
	}

	testes := []struct {
		nome      string
		modificar func(*model.Aluno)
		erro      string
	}{
		{nome: "válido"},
		{
			nome: "instituição obrigatória",
			modificar: func(aluno *model.Aluno) {
				aluno.InstituicaoID = uuid.Nil
			},
			erro: "instituição do aluno é obrigatória",
		},
		{
			nome: "nome obrigatório",
			modificar: func(aluno *model.Aluno) {
				aluno.Nome = "  "
			},
			erro: "nome do aluno é obrigatório",
		},
		{
			nome: "CPF só aceita dígitos",
			modificar: func(aluno *model.Aluno) {
				aluno.CPF = "1234567890A"
			},
			erro: "CPF do aluno deve conter até 11 dígitos",
		},
		{
			nome: "nascimento obrigatório",
			modificar: func(aluno *model.Aluno) {
				aluno.DataNascimento = time.Time{}
			},
			erro: "data de nascimento do aluno é obrigatória",
		},
		{
			nome: "e-mail inválido",
			modificar: func(aluno *model.Aluno) {
				aluno.Email = "inválido"
			},
			erro: "e-mail do aluno inválido",
		},
		{
			nome: "status inválido",
			modificar: func(aluno *model.Aluno) {
				aluno.Status = "DESCONHECIDO"
			},
			erro: "status do aluno é inválido",
		},
	}

	for _, teste := range testes {
		t.Run(teste.nome, func(t *testing.T) {
			aluno := alunoValido
			if teste.modificar != nil {
				teste.modificar(&aluno)
			}
			err := ValidarAluno(aluno)
			if teste.erro == "" && err != nil {
				t.Fatalf("ValidarAluno() retornou erro inesperado: %v", err)
			}
			if teste.erro != "" && (err == nil || err.Error() != teste.erro) {
				t.Fatalf("erro = %v; esperado %q", err, teste.erro)
			}
		})
	}
}

func TestValidarResponsavelEVinculo(t *testing.T) {
	responsavel := model.Responsavel{
		Nome: "Responsável Exemplo", CPF: "12345678901",
		Email: "responsavel@example.com", Telefone: "11999999999",
	}
	if err := ValidarResponsavel(responsavel); err != nil {
		t.Fatalf("responsável válido retornou erro: %v", err)
	}
	responsavel.Nome = " "
	if err := ValidarResponsavel(responsavel); err == nil {
		t.Fatal("esperava erro para nome vazio")
	}

	vinculo := model.AlunoResponsavel{
		AlunoID: uuid.New(), ResponsavelID: uuid.New(), Parentesco: "MÃE",
	}
	if err := ValidarVinculoAlunoResponsavel(vinculo); err != nil {
		t.Fatalf("vínculo válido retornou erro: %v", err)
	}
	vinculo.ResponsavelID = uuid.Nil
	if err := ValidarVinculoAlunoResponsavel(vinculo); err == nil {
		t.Fatal("esperava erro para responsável ausente no vínculo")
	}
}

func TestTransicionarMatricula(t *testing.T) {
	testes := []struct {
		atual model.StatusMatricula
		novo  model.StatusMatricula
		erro  bool
	}{
		{atual: model.StatusMatriculaAtiva, novo: model.StatusMatriculaCancelada},
		{atual: model.StatusMatriculaAtiva, novo: model.StatusMatriculaTrancada},
		{atual: model.StatusMatriculaAtiva, novo: model.StatusMatriculaConcluida},
		{atual: model.StatusMatriculaCancelada, novo: model.StatusMatriculaAtiva},
		{atual: model.StatusMatriculaTrancada, novo: model.StatusMatriculaAtiva},
		{atual: model.StatusMatriculaConcluida, novo: model.StatusMatriculaAtiva, erro: true},
		{atual: model.StatusMatriculaCancelada, novo: model.StatusMatriculaConcluida, erro: true},
		{atual: model.StatusMatriculaAtiva, novo: model.StatusMatriculaAtiva, erro: true},
	}

	for _, teste := range testes {
		t.Run(string(teste.atual)+"->"+string(teste.novo), func(t *testing.T) {
			err := TransicionarMatricula(teste.atual, teste.novo)
			if teste.erro && !errors.Is(err, ErrTransicaoMatriculaInvalida) {
				t.Fatalf("erro = %v; esperado ErrTransicaoMatriculaInvalida", err)
			}
			if !teste.erro && err != nil {
				t.Fatalf("transição válida retornou erro: %v", err)
			}
		})
	}
}
