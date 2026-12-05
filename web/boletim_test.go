package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/avelinobego/gestao_pedagogica/model"
	"github.com/google/uuid"
)

func TestBoletimExibeMediaParcialSemDefinirAprovacao(t *testing.T) {
	turmaID, alunoID, disciplinaID := uuid.New(), uuid.New(), uuid.New()
	useCases := &fakeBoletimUseCases{
		turmas: []model.Turma{{ID: turmaID, Nome: "6º Ano A", AnoLetivo: 2026}},
		boletins: []model.BoletimAluno{{
			AlunoID: alunoID, AlunoNome: "Ana Souza", TurmaID: turmaID,
			TurmaNome: "6º Ano A", AnoLetivo: 2026, StatusGeral: model.StatusEmAndamento,
			Disciplinas: []model.DisciplinaResumo{{
				DisciplinaID: disciplinaID,
				Nome:         "Matemática",
				Status:       model.StatusEmAndamento,
				NotasPeriodo: []model.ConsolidadoPeriodo{{
					PeriodoNome: "1º Bimestre", MediaCalculada: 825, TotalAusencias: 2,
				}},
			}},
		}},
	}
	handler, err := NewBoletimHandler(useCases)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/boletins/turmas/"+turmaID.String(), nil)
	req = req.WithContext(context.WithValue(req.Context(), usuarioContextKey{}, model.Usuario{Papel: model.PapelAdmin}))
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", res.Code, res.Body.String())
	}
	for _, esperado := range []string{"Ana Souza", "Matemática", "1º Bimestre", "8,25", "2", "regras de aprovação"} {
		if !strings.Contains(res.Body.String(), esperado) {
			t.Errorf("boletim não contém %q", esperado)
		}
	}
}
