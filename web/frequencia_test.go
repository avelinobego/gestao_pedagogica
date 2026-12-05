package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/avelinobego/gestao_pedagogica/model"
	"github.com/google/uuid"
)

func TestNovaChamadaExigeSituacaoParaCadaAluno(t *testing.T) {
	alunoID, turmaID, periodoID := uuid.New(), uuid.New(), uuid.New()
	useCases := &fakeFrequenciaUseCases{
		alunos: []model.AlunoChamada{{AlunoID: alunoID, AlunoNome: "Ana"}},
	}
	handler, err := NewFrequenciaHandler(useCases)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet,
		"/frequencia/nova?turma_id="+turmaID.String()+
			"&periodo_letivo_id="+periodoID.String()+
			"&data_aula=2026-03-20&numero_aula=2", nil)
	req = req.WithContext(context.WithValue(req.Context(), usuarioContextKey{}, model.Usuario{Papel: model.PapelAdmin}))
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", res.Code, res.Body.String())
	}
	if !strings.Contains(res.Body.String(), "Ausente — justificada") ||
		!strings.Contains(res.Body.String(), `name="situacao_`+alunoID.String()+`" required`) {
		t.Errorf("formulário não exige uma situação para o aluno: %s", res.Body.String())
	}
}

func TestNovaChamadaRejeitaDataEAulaInvalidas(t *testing.T) {
	handler, err := NewFrequenciaHandler(&fakeFrequenciaUseCases{})
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{
		"/frequencia/nova?data_aula=20-03-2026",
		"/frequencia/nova?numero_aula=abc",
		"/frequencia/nova?numero_aula=0",
	} {
		t.Run(path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			req = req.WithContext(context.WithValue(req.Context(), usuarioContextKey{}, model.Usuario{Papel: model.PapelAdmin}))
			res := httptest.NewRecorder()
			handler.ServeHTTP(res, req)
			if res.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, esperava %d", res.Code, http.StatusBadRequest)
			}
		})
	}
}

func TestRegistrarChamadaValidaJustificativa(t *testing.T) {
	aluno1, aluno2 := uuid.New(), uuid.New()
	turmaID, periodoID := uuid.New(), uuid.New()
	useCases := &fakeFrequenciaUseCases{}
	handler, err := NewFrequenciaHandler(useCases)
	if err != nil {
		t.Fatal(err)
	}
	form := url.Values{
		"turma_id":                      {turmaID.String()},
		"periodo_letivo_id":             {periodoID.String()},
		"data_aula":                     {"2026-03-20"},
		"numero_aula":                   {"1"},
		"aluno_id":                      {aluno1.String(), aluno2.String()},
		"situacao_" + aluno1.String():   {"AUSENTE_JUSTIFICADA"},
		"observacao_" + aluno1.String(): {"Atestado"},
		"situacao_" + aluno2.String():   {"PRESENTE"},
	}
	req := httptest.NewRequest(http.MethodPost, "/frequencia", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req = req.WithContext(context.WithValue(req.Context(), usuarioContextKey{}, model.Usuario{
		ID: uuid.New(), Papel: model.PapelAdmin,
	}))
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, body = %s", res.Code, res.Body.String())
	}
	if len(useCases.registrados) != 2 || useCases.registrados[0].Situacao != model.FrequenciaAusenteJustificada ||
		useCases.registrados[0].Observacao != "Atestado" {
		t.Fatalf("chamada registrada incorretamente: %#v", useCases.registrados)
	}
	if !useCases.chamada.DataAula.Equal(time.Date(2026, 3, 20, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("data da aula não normalizada: %v", useCases.chamada.DataAula)
	}
}

func TestRegistrarChamadaRejeitaJustificativaAusente(t *testing.T) {
	alunoID := uuid.New()
	form := url.Values{
		"turma_id":                     {uuid.NewString()},
		"periodo_letivo_id":            {uuid.NewString()},
		"data_aula":                    {"2026-03-20"},
		"numero_aula":                  {"1"},
		"aluno_id":                     {alunoID.String()},
		"situacao_" + alunoID.String(): {"AUSENTE_JUSTIFICADA"},
	}
	useCases := &fakeFrequenciaUseCases{}
	handler, err := NewFrequenciaHandler(useCases)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/frequencia", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req = req.WithContext(context.WithValue(req.Context(), usuarioContextKey{}, model.Usuario{
		ID: uuid.New(), Papel: model.PapelAdmin,
	}))
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusBadRequest || useCases.registrados != nil {
		t.Fatalf("status = %d, registros = %#v", res.Code, useCases.registrados)
	}
}
