package domain

import (
	"errors"
	"testing"
	"time"

	"github.com/avelinobego/gestao_pedagogica/model"
	"github.com/google/uuid"
)

func TestValidarMatricula(t *testing.T) {
	dataMatricula := time.Date(2026, time.March, 10, 0, 0, 0, 0, time.UTC)
	dataConclusao := time.Date(2026, time.March, 20, 0, 0, 0, 0, time.UTC)
	matriculaValida := model.Matricula{
		AlunoID:       uuid.New(),
		TurmaID:       uuid.New(),
		Numero:        "MAT-001",
		DataMatricula: dataMatricula,
		DataConclusao: &dataConclusao,
		Status:        model.StatusMatriculaAtiva,
	}

	testes := []struct {
		nome      string
		modificar func(*model.Matricula)
		erro      string
	}{
		{
			nome: "válida",
		},
		{
			nome: "aluno obrigatório",
			modificar: func(matricula *model.Matricula) {
				matricula.AlunoID = uuid.Nil
			},
			erro: "aluno da matrícula é obrigatório",
		},
		{
			nome: "turma obrigatória",
			modificar: func(matricula *model.Matricula) {
				matricula.TurmaID = uuid.Nil
			},
			erro: "turma da matrícula é obrigatória",
		},
		{
			nome: "número obrigatório",
			modificar: func(matricula *model.Matricula) {
				matricula.Numero = " \t "
			},
			erro: "número da matrícula é obrigatório",
		},
		{
			nome: "número limitado a 30 caracteres",
			modificar: func(matricula *model.Matricula) {
				matricula.Numero = "1234567890123456789012345678901"
			},
			erro: "número da matrícula não pode exceder 30 caracteres",
		},
		{
			nome: "data da matrícula obrigatória",
			modificar: func(matricula *model.Matricula) {
				matricula.DataMatricula = time.Time{}
			},
			erro: "data da matrícula é obrigatória",
		},
		{
			nome: "conclusão não pode anteceder matrícula",
			modificar: func(matricula *model.Matricula) {
				data := time.Date(2026, time.March, 9, 23, 59, 0, 0, time.UTC)
				matricula.DataConclusao = &data
			},
			erro: "data de conclusão não pode ser anterior à data da matrícula",
		},
		{
			nome: "status precisa ser permitido",
			modificar: func(matricula *model.Matricula) {
				matricula.Status = "DESCONHECIDO"
			},
			erro: "status da matrícula é inválido",
		},
	}

	for _, teste := range testes {
		t.Run(teste.nome, func(t *testing.T) {
			matricula := matriculaValida
			if teste.modificar != nil {
				teste.modificar(&matricula)
			}

			err := ValidarMatricula(matricula)
			if teste.erro == "" && err != nil {
				t.Fatalf("esperava matrícula válida, recebeu erro: %v", err)
			}
			if teste.erro != "" && (err == nil || err.Error() != teste.erro) {
				t.Fatalf("esperava erro %q, recebeu %v", teste.erro, err)
			}
		})
	}
}

func TestValidarMatriculaPermiteDatasDeConclusaoNoMesmoDia(t *testing.T) {
	dataMatricula := time.Date(2026, time.March, 10, 18, 0, 0, 0, time.FixedZone("UTC-3", -3*60*60))
	dataConclusao := time.Date(2026, time.March, 10, 8, 0, 0, 0, time.UTC)
	matricula := model.Matricula{
		AlunoID:       uuid.New(),
		TurmaID:       uuid.New(),
		Numero:        "MAT-002",
		DataMatricula: dataMatricula,
		DataConclusao: &dataConclusao,
		Status:        model.StatusMatriculaConcluida,
	}

	if err := ValidarMatricula(matricula); err != nil {
		t.Fatalf("esperava datas no mesmo dia como válidas, recebeu erro: %v", err)
	}
}

func TestValidarMatriculaPermiteStatusConhecidos(t *testing.T) {
	statuses := []model.StatusMatricula{
		model.StatusMatriculaAtiva,
		model.StatusMatriculaConcluida,
		model.StatusMatriculaCancelada,
		model.StatusMatriculaTrancada,
	}
	for _, status := range statuses {
		t.Run(string(status), func(t *testing.T) {
			matricula := model.Matricula{
				AlunoID:       uuid.New(),
				TurmaID:       uuid.New(),
				Numero:        "MAT-003",
				DataMatricula: time.Date(2026, time.March, 10, 0, 0, 0, 0, time.UTC),
				Status:        status,
			}
			if err := ValidarMatricula(matricula); err != nil {
				t.Fatalf("esperava status %q como válido, recebeu erro: %v", status, err)
			}
		})
	}
}

func TestAtivarMatricula(t *testing.T) {
	testes := []struct {
		nome        string
		statusAtual model.StatusMatricula
		esperado    model.StatusMatricula
		erro        bool
	}{
		{
			nome:        "reativar matrícula cancelada",
			statusAtual: model.StatusMatriculaCancelada,
			esperado:    model.StatusMatriculaAtiva,
		},
		{
			nome:        "reativar matrícula trancada",
			statusAtual: model.StatusMatriculaTrancada,
			esperado:    model.StatusMatriculaAtiva,
		},
		{
			nome:        "não reativar matrícula ativa",
			statusAtual: model.StatusMatriculaAtiva,
			erro:        true,
		},
		{
			nome:        "não ativar matrícula concluída",
			statusAtual: model.StatusMatriculaConcluida,
			erro:        true,
		},
	}

	for _, teste := range testes {
		t.Run(teste.nome, func(t *testing.T) {
			status, err := AtivarMatricula(teste.statusAtual)
			if teste.erro {
				if err == nil {
					t.Fatal("esperava erro de transição de status")
				}
				return
			}
			if err != nil {
				t.Fatalf("AtivarMatricula() retornou erro: %v", err)
			}
			if status != teste.esperado {
				t.Errorf("status = %q; esperado %q", status, teste.esperado)
			}
		})
	}
}

func TestValidarElegibilidadeMatricula(t *testing.T) {
	instituicaoID := uuid.New()
	aluno := model.Aluno{
		ID:            uuid.New(),
		InstituicaoID: instituicaoID,
		Status:        model.StatusAlunoAtivo,
	}
	turma := model.Turma{
		ID:            uuid.New(),
		InstituicaoID: instituicaoID,
		Status:        model.StatusTurmaAtiva,
	}

	testes := []struct {
		nome      string
		modificar func(*model.Aluno, *model.Turma)
		erro      error
	}{
		{
			nome: "aluno e turma elegíveis",
		},
		{
			nome: "aluno inativo",
			modificar: func(aluno *model.Aluno, _ *model.Turma) {
				aluno.Status = model.StatusAlunoInativo
			},
			erro: ErrAlunoMatriculaInativo,
		},
		{
			nome: "turma encerrada",
			modificar: func(_ *model.Aluno, turma *model.Turma) {
				turma.Status = model.StatusTurmaEncerrada
			},
			erro: ErrTurmaMatriculaInativa,
		},
		{
			nome: "turma planejada",
			modificar: func(_ *model.Aluno, turma *model.Turma) {
				turma.Status = model.StatusTurmaPlanejada
			},
			erro: ErrTurmaMatriculaInativa,
		},
		{
			nome: "instituições diferentes",
			modificar: func(aluno *model.Aluno, _ *model.Turma) {
				aluno.InstituicaoID = uuid.New()
			},
			erro: ErrInstituicaoMatriculaIncompativel,
		},
	}

	for _, teste := range testes {
		t.Run(teste.nome, func(t *testing.T) {
			alunoTeste, turmaTeste := aluno, turma
			if teste.modificar != nil {
				teste.modificar(&alunoTeste, &turmaTeste)
			}

			err := ValidarElegibilidadeMatricula(alunoTeste, turmaTeste)
			if !errors.Is(err, teste.erro) {
				t.Fatalf("ValidarElegibilidadeMatricula() error = %v; esperado %v", err, teste.erro)
			}
		})
	}
}
