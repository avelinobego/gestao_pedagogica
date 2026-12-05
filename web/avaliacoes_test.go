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

func TestParseNota(t *testing.T) {
	for _, tt := range []struct {
		texto string
		valor int
		err   bool
	}{
		{texto: "0", valor: 0},
		{texto: "7.5", valor: 750},
		{texto: "8,25", valor: 825},
		{texto: "10.00", valor: 1000},
		{texto: "10,01", err: true},
		{texto: "1.234", err: true},
		{texto: "1,2.3", err: true},
		{texto: "-1", err: true},
		{texto: "+1", err: true},
		{texto: "abc", err: true},
	} {
		t.Run(tt.texto, func(t *testing.T) {
			valor, err := parseNota(tt.texto)
			if (err != nil) != tt.err {
				t.Fatalf("parseNota(%q) erro = %v, esperado erro %v", tt.texto, err, tt.err)
			}
			if err == nil && valor != tt.valor {
				t.Errorf("parseNota(%q) = %d, esperado %d", tt.texto, valor, tt.valor)
			}
		})
	}
}

func TestNovaAvaliacaoRenderizaFormulario(t *testing.T) {
	useCases := &fakeAvaliacaoUseCases{
		turmas: []model.Turma{{ID: uuid.New(), Nome: "6º Ano A", AnoLetivo: 2026}},
		disciplinas: []model.Disciplina{{
			ID: uuid.New(), Nome: "Matemática",
		}},
		periodos: []model.PeriodoLetivo{{
			ID: uuid.New(), Nome: "1º Bimestre", AnoLetivo: 2026,
		}},
	}
	handler, err := NewAvaliacoesHandler(useCases)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/avaliacoes/nova", nil)
	req = req.WithContext(context.WithValue(req.Context(), usuarioContextKey{}, model.Usuario{Papel: model.PapelAdmin}))
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", res.Code, res.Body.String())
	}
	for _, esperado := range []string{"Criar avaliação", "6º Ano A", "Matemática", "1º Bimestre"} {
		if !strings.Contains(res.Body.String(), esperado) {
			t.Errorf("formulário não contém %q", esperado)
		}
	}
}

func TestCriarAvaliacaoConverteNotaMaximaEmCentésimos(t *testing.T) {
	turmaID, disciplinaID, periodoID := uuid.New(), uuid.New(), uuid.New()
	useCases := &fakeAvaliacaoUseCases{
		turmas:      []model.Turma{{ID: turmaID}},
		disciplinas: []model.Disciplina{{ID: disciplinaID}},
		periodos:    []model.PeriodoLetivo{{ID: periodoID}},
	}
	handler, err := NewAvaliacoesHandler(useCases)
	if err != nil {
		t.Fatal(err)
	}
	form := url.Values{
		"titulo":            {"Prova"},
		"tipo":              {"PROVA"},
		"peso":              {"2"},
		"nota_maxima":       {"8,50"},
		"turma_id":          {turmaID.String()},
		"disciplina_id":     {disciplinaID.String()},
		"periodo_letivo_id": {periodoID.String()},
		"data_aplicacao":    {"2026-03-20"},
	}
	req := httptest.NewRequest(http.MethodPost, "/avaliacoes", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req = req.WithContext(context.WithValue(req.Context(), usuarioContextKey{}, model.Usuario{
		ID: uuid.New(), Papel: model.PapelAdmin,
	}))
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, body = %q", res.Code, res.Body.String())
	}
	if useCases.created == nil || useCases.created.NotaMaxima != 850 {
		t.Fatalf("avaliação criada com nota máxima inesperada: %#v", useCases.created)
	}
	if useCases.created.DataAplicacao.Hour() != 12 || useCases.created.DataAplicacao.Location() != time.UTC {
		t.Errorf("data de aplicação não foi normalizada para meio-dia UTC: %v", useCases.created.DataAplicacao)
	}
}

func TestRegistrarNotasRejeitaNotaForaDaEscala(t *testing.T) {
	alunoID, avaliacaoID := uuid.New(), uuid.New()
	useCases := &fakeAvaliacaoUseCases{
		alunos: []model.AlunoAvaliacao{{AlunoID: alunoID, AlunoNome: "Ana"}},
	}
	handler, err := NewAvaliacoesHandler(useCases)
	if err != nil {
		t.Fatal(err)
	}
	form := url.Values{"nota_" + alunoID.String(): {"10.01"}}
	req := httptest.NewRequest(http.MethodPost, "/avaliacoes/"+avaliacaoID.String()+"/notas", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req = req.WithContext(context.WithValue(req.Context(), usuarioContextKey{}, model.Usuario{
		ID: uuid.New(), Papel: model.PapelAdmin,
	}))
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusBadRequest {
		t.Fatalf("status = %d; esperado %d", res.Code, http.StatusBadRequest)
	}
	if useCases.registradas != nil {
		t.Fatal("nota inválida chegou ao serviço")
	}
}
