package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/avelinobego/gestao_pedagogica/model"
	"github.com/google/uuid"
)

type fakePoliticaAvaliacaoUseCases struct {
	instituicoes []model.InstituicaoEnsino
	turmas       []model.Turma
	disciplinas  []model.Disciplina
	periodos     []model.PeriodoLetivo
	alunos       []model.Aluno
	politicas    []model.PoliticaAvaliacao
	criada       *model.PoliticaAvaliacao
	recuperacao  *model.NotaRecuperacao
}

func (f *fakePoliticaAvaliacaoUseCases) ListarPoliticas(context.Context) ([]model.PoliticaAvaliacao, error) {
	return f.politicas, nil
}
func (f *fakePoliticaAvaliacaoUseCases) ListarInstituicoes(context.Context) ([]model.InstituicaoEnsino, error) {
	return f.instituicoes, nil
}
func (f *fakePoliticaAvaliacaoUseCases) ListarTurmas(context.Context) ([]model.Turma, error) {
	return f.turmas, nil
}
func (f *fakePoliticaAvaliacaoUseCases) ListarDisciplinas(context.Context) ([]model.Disciplina, error) {
	return f.disciplinas, nil
}
func (f *fakePoliticaAvaliacaoUseCases) ListarPeriodos(context.Context) ([]model.PeriodoLetivo, error) {
	return f.periodos, nil
}
func (f *fakePoliticaAvaliacaoUseCases) ListarAlunos(context.Context, uuid.UUID) ([]model.Aluno, error) {
	return f.alunos, nil
}
func (f *fakePoliticaAvaliacaoUseCases) CriarVersao(_ context.Context, politica *model.PoliticaAvaliacao, _ model.Usuario) error {
	f.criada = politica
	return nil
}
func (f *fakePoliticaAvaliacaoUseCases) Ativar(context.Context, uuid.UUID, model.Usuario) error {
	return nil
}
func (f *fakePoliticaAvaliacaoUseCases) FecharAno(context.Context, uuid.UUID, int, model.Usuario) error {
	return nil
}
func (f *fakePoliticaAvaliacaoUseCases) RegistrarRecuperacao(
	_ context.Context,
	nota model.NotaRecuperacao,
	_ model.Usuario,
) error {
	f.recuperacao = &nota
	return nil
}

func TestNovaPoliticaRenderizaConfiguracaoSemDefaults(t *testing.T) {
	useCases := &fakePoliticaAvaliacaoUseCases{
		instituicoes: []model.InstituicaoEnsino{{ID: uuid.New(), Nome: "Escola Teste"}},
	}
	handler, err := NewPoliticaAvaliacaoHandler(useCases)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/politicas-avaliacao/nova", nil)
	req = req.WithContext(context.WithValue(req.Context(), usuarioContextKey{}, model.Usuario{Papel: model.PapelAdmin}))
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", res.Code, res.Body.String())
	}
	for _, expected := range []string{"Escola Teste", "A definir", "Salvar rascunho"} {
		if !strings.Contains(res.Body.String(), expected) {
			t.Errorf("formulário não contém %q", expected)
		}
	}
}

func TestListaPoliticaRenderizaAcaoEVersionamento(t *testing.T) {
	instituicaoID := uuid.New()
	mediaAprovacao, frequenciaMinima := 700, 9000
	useCases := &fakePoliticaAvaliacaoUseCases{
		instituicoes: []model.InstituicaoEnsino{{ID: instituicaoID, Nome: "Escola Teste"}},
		politicas: []model.PoliticaAvaliacao{{
			ID: uuid.New(), InstituicaoID: instituicaoID, InstituicaoNome: "Escola Teste",
			AnoLetivo: 2026, Versao: 2, Status: model.StatusPoliticaAtiva,
			MediaAprovacao: &mediaAprovacao, FrequenciaMinima: &frequenciaMinima,
		}},
	}
	handler, err := NewPoliticaAvaliacaoHandler(useCases)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/politicas-avaliacao", nil)
	req = req.WithContext(context.WithValue(req.Context(), usuarioContextKey{}, model.Usuario{Papel: model.PapelAdmin}))
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", res.Code, res.Body.String())
	}
	for _, expected := range []string{"Escola Teste", "2026", "ATIVA", "Fechar ano e calcular resultados"} {
		if !strings.Contains(res.Body.String(), expected) {
			t.Errorf("listagem não contém %q", expected)
		}
	}
}

func TestCriarPoliticaArmazenaCritériosEmCentésimos(t *testing.T) {
	instituicaoID := uuid.New()
	useCases := &fakePoliticaAvaliacaoUseCases{
		instituicoes: []model.InstituicaoEnsino{{ID: instituicaoID, Nome: "Escola Teste"}},
	}
	handler, err := NewPoliticaAvaliacaoHandler(useCases)
	if err != nil {
		t.Fatal(err)
	}
	form := url.Values{
		"instituicao_id":           {instituicaoID.String()},
		"ano_letivo":               {"2026"},
		"media_aprovacao":          {"7,25"},
		"frequencia_minima":        {"85,50"},
		"media_minima_recuperacao": {"5.00"},
		"escopo_recuperacao":       {"ANUAL"},
		"metodo_media_anual":       {"MEDIA_PERIODOS"},
		"formula_recuperacao":      {"MAIOR_NOTA"},
	}
	req := httptest.NewRequest(http.MethodPost, "/politicas-avaliacao", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req = req.WithContext(context.WithValue(req.Context(), usuarioContextKey{}, model.Usuario{
		ID: uuid.New(), Papel: model.PapelAdmin,
	}))
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, body = %s", res.Code, res.Body.String())
	}
	if useCases.criada == nil || useCases.criada.Status != model.StatusPoliticaRascunho {
		t.Fatalf("rascunho não chegou ao serviço: %#v", useCases.criada)
	}
	if useCases.criada.MediaAprovacao == nil || *useCases.criada.MediaAprovacao != 725 ||
		useCases.criada.FrequenciaMinima == nil || *useCases.criada.FrequenciaMinima != 8550 ||
		useCases.criada.MediaMinimaRecuperacao == nil || *useCases.criada.MediaMinimaRecuperacao != 500 {
		t.Fatalf("critérios não convertidos para unidades inteiras: %#v", useCases.criada)
	}
}

func TestRegistrarRecuperacaoConverteNota(t *testing.T) {
	turmaID, alunoID, disciplinaID := uuid.New(), uuid.New(), uuid.New()
	useCases := &fakePoliticaAvaliacaoUseCases{
		turmas:      []model.Turma{{ID: turmaID}},
		disciplinas: []model.Disciplina{{ID: disciplinaID}},
		alunos:      []model.Aluno{{ID: alunoID, Nome: "Ana"}},
	}
	handler, err := NewPoliticaAvaliacaoHandler(useCases)
	if err != nil {
		t.Fatal(err)
	}
	form := url.Values{
		"turma_id":      {turmaID.String()},
		"aluno_id":      {alunoID.String()},
		"disciplina_id": {disciplinaID.String()},
		"valor":         {"8,50"},
	}
	req := httptest.NewRequest(http.MethodPost, "/recuperacoes", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req = req.WithContext(context.WithValue(req.Context(), usuarioContextKey{}, model.Usuario{
		ID: uuid.New(), Papel: model.PapelAdmin,
	}))
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, body = %s", res.Code, res.Body.String())
	}
	if useCases.recuperacao == nil || useCases.recuperacao.Valor != 850 ||
		useCases.recuperacao.AlunoID != alunoID || useCases.recuperacao.PeriodoLetivoID != nil {
		t.Fatalf("nota de recuperação inesperada: %#v", useCases.recuperacao)
	}
}

func TestPoliticaBloqueiaProfessor(t *testing.T) {
	handler, err := NewPoliticaAvaliacaoHandler(&fakePoliticaAvaliacaoUseCases{})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/politicas-avaliacao", nil)
	req = req.WithContext(context.WithValue(req.Context(), usuarioContextKey{}, model.Usuario{Papel: model.PapelProfessor}))
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusForbidden {
		t.Fatalf("status = %d; esperado %d", res.Code, http.StatusForbidden)
	}
}

func TestParsePercentualOpcional(t *testing.T) {
	for _, test := range []struct {
		input string
		want  int
		valid bool
	}{
		{"", 0, true},
		{"85,5", 8550, true},
		{"100.00", 10000, true},
		{"100.01", 0, false},
		{"1.234", 0, false},
		{"-1", 0, false},
	} {
		t.Run(test.input, func(t *testing.T) {
			value, err := parsePercentualOpcional(test.input)
			if (err == nil) != test.valid {
				t.Fatalf("erro = %v, válido = %v", err, test.valid)
			}
			if test.valid && value == nil && test.input != "" {
				t.Fatal("percentual válido não produziu valor")
			}
			if value != nil && *value != test.want {
				t.Fatalf("valor = %d, esperado %d", *value, test.want)
			}
		})
	}
}
