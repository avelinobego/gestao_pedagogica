package web

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/avelinobego/gestao_pedagogica/domain"
	"github.com/avelinobego/gestao_pedagogica/model"
	"github.com/google/uuid"
)

type fakeAlunoUseCases struct {
	AlunoUseCases
	alunos          []model.Aluno
	instituicoes    []model.InstituicaoEnsino
	responsaveis    []model.Responsavel
	vinculos        []model.AlunoResponsavel
	aluno           model.Aluno
	responsavel     model.Responsavel
	createdAluno    *model.Aluno
	createdGuardian *model.Responsavel
	updatedVinculo  *model.AlunoResponsavel
	inactivateErr   error
	deleteErr       error
}

func (f *fakeAlunoUseCases) ListarAlunos(context.Context) ([]model.Aluno, error) {
	return f.alunos, nil
}

func (f *fakeAlunoUseCases) BuscarAluno(_ context.Context, id uuid.UUID) (model.Aluno, error) {
	if f.aluno.ID == id {
		return f.aluno, nil
	}
	for _, aluno := range f.alunos {
		if aluno.ID == id {
			return aluno, nil
		}
	}
	return model.Aluno{}, errors.New("aluno não encontrado")
}

func (f *fakeAlunoUseCases) ListarInstituicoes(context.Context) ([]model.InstituicaoEnsino, error) {
	return f.instituicoes, nil
}

func (f *fakeAlunoUseCases) ListarResponsaveis(context.Context) ([]model.Responsavel, error) {
	return f.responsaveis, nil
}

func (f *fakeAlunoUseCases) BuscarResponsavel(_ context.Context, id uuid.UUID) (model.Responsavel, error) {
	if f.responsavel.ID == id {
		return f.responsavel, nil
	}
	return model.Responsavel{}, errors.New("responsável não encontrado")
}

func (f *fakeAlunoUseCases) ListarVinculos(context.Context, uuid.UUID) ([]model.AlunoResponsavel, error) {
	return f.vinculos, nil
}

func (f *fakeAlunoUseCases) CriarAluno(_ context.Context, aluno *model.Aluno) error {
	copia := *aluno
	f.createdAluno = &copia
	return nil
}

func (f *fakeAlunoUseCases) InativarAluno(context.Context, uuid.UUID) error {
	return f.inactivateErr
}

func (f *fakeAlunoUseCases) CriarResponsavel(_ context.Context, responsavel *model.Responsavel) error {
	copia := *responsavel
	f.createdGuardian = &copia
	return nil
}

func (f *fakeAlunoUseCases) ExcluirResponsavel(context.Context, uuid.UUID) error {
	return f.deleteErr
}

func (f *fakeAlunoUseCases) AtualizarVinculo(_ context.Context, vinculo model.AlunoResponsavel) error {
	f.updatedVinculo = &vinculo
	return nil
}

func novoHandlerAlunoTeste(t *testing.T, useCases AlunoUseCases) http.Handler {
	t.Helper()
	handler, err := NewAlunosHandler(useCases)
	if err != nil {
		t.Fatalf("NewAlunosHandler() retornou erro: %v", err)
	}
	return handler
}

func TestListarAlunosRenderizaDados(t *testing.T) {
	id := uuid.New()
	handler := novoHandlerAlunoTeste(t, &fakeAlunoUseCases{
		alunos: []model.Aluno{{ID: id, Nome: "Aluna Exemplo", Status: model.StatusAlunoAtivo}},
	})
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/alunos", nil))

	if res.Code != http.StatusOK ||
		!strings.Contains(res.Body.String(), "Aluna Exemplo") ||
		!strings.Contains(res.Body.String(), id.String()) ||
		!strings.Contains(res.Body.String(), `href="/responsaveis"`) {
		t.Fatalf("resposta = %d: %s", res.Code, res.Body.String())
	}
}

func TestCriarAlunoValidaFormularioERedireciona(t *testing.T) {
	instituicaoID := uuid.New()
	useCases := &fakeAlunoUseCases{instituicoes: []model.InstituicaoEnsino{{
		ID: instituicaoID, Nome: "Escola Exemplo",
	}}}
	form := url.Values{
		"instituicao_id":  {instituicaoID.String()},
		"nome":            {"Aluna Exemplo"},
		"cpf":             {"12345678901"},
		"data_nascimento": {"2014-05-12"},
		"email":           {"aluna@example.com"},
		"uf":              {"SP"},
	}
	req := httptest.NewRequest(http.MethodPost, "/alunos", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res := httptest.NewRecorder()
	novoHandlerAlunoTeste(t, useCases).ServeHTTP(res, req)

	if res.Code != http.StatusSeeOther || res.Header().Get("Location") != "/alunos" {
		t.Fatalf("status = %d, Location = %q", res.Code, res.Header().Get("Location"))
	}
	if useCases.createdAluno == nil ||
		useCases.createdAluno.Status != model.StatusAlunoAtivo ||
		!useCases.createdAluno.DataNascimento.Equal(time.Date(2014, time.May, 12, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("aluno criado inesperado: %+v", useCases.createdAluno)
	}
}

func TestCriarAlunoInvalidoRenderizaErro(t *testing.T) {
	useCases := &fakeAlunoUseCases{instituicoes: []model.InstituicaoEnsino{{ID: uuid.New(), Nome: "Escola"}}}
	form := url.Values{
		"instituicao_id":  {useCases.instituicoes[0].ID.String()},
		"nome":            {"Aluna Exemplo"},
		"cpf":             {"123ABC"},
		"data_nascimento": {"2014-05-12"},
	}
	req := httptest.NewRequest(http.MethodPost, "/alunos", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res := httptest.NewRecorder()
	novoHandlerAlunoTeste(t, useCases).ServeHTTP(res, req)

	if res.Code != http.StatusBadRequest || !strings.Contains(res.Body.String(), "CPF do aluno deve conter") {
		t.Fatalf("status = %d, body = %q", res.Code, res.Body.String())
	}
	if !strings.Contains(res.Body.String(), `action="/alunos"`) {
		t.Errorf("formulário de criação deve preservar sua rota de envio: %s", res.Body.String())
	}
	if useCases.createdAluno != nil {
		t.Fatal("caso de uso não deveria ser chamado com CPF inválido")
	}
}

func TestCriarResponsavelValidaFormularioERedireciona(t *testing.T) {
	useCases := &fakeAlunoUseCases{}
	form := url.Values{
		"nome": {"Responsável Exemplo"}, "cpf": {"12345678901"},
		"email": {"responsavel@example.com"}, "telefone": {"11999999999"},
	}
	req := httptest.NewRequest(http.MethodPost, "/responsaveis", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res := httptest.NewRecorder()
	novoHandlerAlunoTeste(t, useCases).ServeHTTP(res, req)

	if res.Code != http.StatusSeeOther || res.Header().Get("Location") != "/responsaveis" {
		t.Fatalf("status = %d, Location = %q", res.Code, res.Header().Get("Location"))
	}
	if useCases.createdGuardian == nil || useCases.createdGuardian.Nome != "Responsável Exemplo" {
		t.Fatalf("responsável criado inesperado: %+v", useCases.createdGuardian)
	}
}

func TestExcluirResponsavelComVinculosRetornaConflict(t *testing.T) {
	useCases := &fakeAlunoUseCases{deleteErr: domain.ErrResponsavelComVinculos}
	id := uuid.New()
	req := httptest.NewRequest(http.MethodPost, "/responsaveis/"+id.String()+"/excluir", nil)
	res := httptest.NewRecorder()
	novoHandlerAlunoTeste(t, useCases).ServeHTTP(res, req)

	if res.Code != http.StatusConflict ||
		!strings.Contains(res.Body.String(), "Remova os vínculos com alunos") {
		t.Fatalf("status = %d, body = %q", res.Code, res.Body.String())
	}
}

func TestInativarAlunoComMatriculaAtivaRetornaConflict(t *testing.T) {
	useCases := &fakeAlunoUseCases{inactivateErr: domain.ErrAlunoComMatriculasAtivas}
	id := uuid.New()
	req := httptest.NewRequest(http.MethodPost, "/alunos/"+id.String()+"/inativar", nil)
	res := httptest.NewRecorder()
	novoHandlerAlunoTeste(t, useCases).ServeHTTP(res, req)

	if res.Code != http.StatusConflict {
		t.Fatalf("status = %d; esperado %d", res.Code, http.StatusConflict)
	}
}

func TestDetalheAlunoExibeResponsaveisEVinculos(t *testing.T) {
	alunoID, responsavelID := uuid.New(), uuid.New()
	handler := novoHandlerAlunoTeste(t, &fakeAlunoUseCases{
		aluno: model.Aluno{ID: alunoID, Nome: "Aluno Detalhe", Status: model.StatusAlunoAtivo},
		responsaveis: []model.Responsavel{{
			ID: responsavelID, Nome: "Responsável Exemplo",
		}},
		vinculos: []model.AlunoResponsavel{{
			AlunoID: alunoID, ResponsavelID: responsavelID, Parentesco: "MÃE", Principal: true,
		}},
	})
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/alunos/"+alunoID.String(), nil))

	if res.Code != http.StatusOK ||
		!strings.Contains(res.Body.String(), "Responsável Exemplo") ||
		!strings.Contains(res.Body.String(), "MÃE") ||
		!strings.Contains(res.Body.String(), `/alunos/`+alunoID.String()+`/responsaveis`) ||
		!strings.Contains(res.Body.String(), `/alunos/`+alunoID.String()+`/matriculas`) {
		t.Fatalf("status = %d, body = %q", res.Code, res.Body.String())
	}
}
