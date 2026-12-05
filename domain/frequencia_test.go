package domain

import (
	"testing"

	"github.com/avelinobego/gestao_pedagogica/model"
	"github.com/google/uuid"
)

func TestValidarAlunoChamada(t *testing.T) {
	testes := []struct {
		nome       string
		aluno      model.AlunoChamada
		esperaErro bool
	}{
		{
			nome:  "presente",
			aluno: model.AlunoChamada{AlunoID: uuid.New(), Situacao: model.FrequenciaPresente},
		},
		{
			nome:  "ausente",
			aluno: model.AlunoChamada{AlunoID: uuid.New(), Situacao: model.FrequenciaAusente},
		},
		{
			nome: "ausência justificada",
			aluno: model.AlunoChamada{
				AlunoID: uuid.New(), Situacao: model.FrequenciaAusenteJustificada, Observacao: "Atestado entregue",
			},
		},
		{
			nome: "justificativa obrigatória",
			aluno: model.AlunoChamada{
				AlunoID: uuid.New(), Situacao: model.FrequenciaAusenteJustificada,
			},
			esperaErro: true,
		},
		{
			nome: "situação inválida",
			aluno: model.AlunoChamada{
				AlunoID: uuid.New(), Situacao: "ATRASADO",
			},
			esperaErro: true,
		},
	}

	for _, tt := range testes {
		t.Run(tt.nome, func(t *testing.T) {
			err := ValidarAlunoChamada(tt.aluno)
			if (err != nil) != tt.esperaErro {
				t.Fatalf("ValidarAlunoChamada() erro = %v, esperaErro %v", err, tt.esperaErro)
			}
		})
	}
}
