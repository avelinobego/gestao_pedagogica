package web

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"html/template"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/avelinobego/gestao_pedagogica/domain"
	"github.com/avelinobego/gestao_pedagogica/model"
	"github.com/avelinobego/gestao_pedagogica/service"
	"github.com/avelinobego/gestao_pedagogica/shared/plataforma"
	"github.com/google/uuid"
	"github.com/lib/pq"
)

type AlunoUseCases interface {
	ListarAlunos(context.Context) ([]model.Aluno, error)
	BuscarAluno(context.Context, uuid.UUID) (model.Aluno, error)
	ListarInstituicoes(context.Context) ([]model.InstituicaoEnsino, error)
	ListarResponsaveis(context.Context) ([]model.Responsavel, error)
	BuscarResponsavel(context.Context, uuid.UUID) (model.Responsavel, error)
	ListarVinculos(context.Context, uuid.UUID) ([]model.AlunoResponsavel, error)
	CriarAluno(context.Context, *model.Aluno) error
	AtualizarAluno(context.Context, model.Aluno) error
	InativarAluno(context.Context, uuid.UUID) error
	CriarResponsavel(context.Context, *model.Responsavel) error
	AtualizarResponsavel(context.Context, model.Responsavel) error
	ExcluirResponsavel(context.Context, uuid.UUID) error
	CriarVinculo(context.Context, model.AlunoResponsavel) error
	AtualizarVinculo(context.Context, model.AlunoResponsavel) error
	ExcluirVinculo(context.Context, uuid.UUID, uuid.UUID) error
}

type AlunoService struct{}

func (AlunoService) ListarAlunos(ctx context.Context) ([]model.Aluno, error) {
	return service.ListarTodosAlunos(ctx)
}

func (AlunoService) BuscarAluno(ctx context.Context, id uuid.UUID) (model.Aluno, error) {
	return service.BuscarAluno(ctx, id)
}

func (AlunoService) ListarInstituicoes(ctx context.Context) ([]model.InstituicaoEnsino, error) {
	return service.ListarTodasInstituicoes(ctx)
}

func (AlunoService) ListarResponsaveis(ctx context.Context) ([]model.Responsavel, error) {
	return service.ListarTodosResponsaveis(ctx)
}

func (AlunoService) BuscarResponsavel(ctx context.Context, id uuid.UUID) (model.Responsavel, error) {
	return service.BuscarResponsavel(ctx, id)
}

func (AlunoService) ListarVinculos(ctx context.Context, alunoID uuid.UUID) ([]model.AlunoResponsavel, error) {
	return service.ListarVinculosPorAluno(ctx, alunoID)
}

func (AlunoService) CriarAluno(ctx context.Context, aluno *model.Aluno) error {
	return plataforma.Executar(ctx, service.CriarAluno(aluno))
}

func (AlunoService) AtualizarAluno(ctx context.Context, aluno model.Aluno) error {
	return plataforma.Executar(ctx, service.AtualizarAluno(aluno))
}

func (AlunoService) InativarAluno(ctx context.Context, id uuid.UUID) error {
	return plataforma.Executar(ctx, service.InativarAluno(id))
}

func (AlunoService) CriarResponsavel(ctx context.Context, responsavel *model.Responsavel) error {
	return plataforma.Executar(ctx, service.CriarResponsavel(responsavel))
}

func (AlunoService) AtualizarResponsavel(ctx context.Context, responsavel model.Responsavel) error {
	return plataforma.Executar(ctx, service.AtualizarResponsavel(responsavel))
}

func (AlunoService) ExcluirResponsavel(ctx context.Context, id uuid.UUID) error {
	return plataforma.Executar(ctx, service.ExcluirResponsavel(id))
}

func (AlunoService) CriarVinculo(ctx context.Context, vinculo model.AlunoResponsavel) error {
	return plataforma.Executar(ctx, service.CriarVinculoAlunoResponsavel(vinculo))
}

func (AlunoService) AtualizarVinculo(ctx context.Context, vinculo model.AlunoResponsavel) error {
	return plataforma.Executar(ctx, service.AtualizarVinculoAlunoResponsavel(vinculo))
}

func (AlunoService) ExcluirVinculo(ctx context.Context, alunoID, responsavelID uuid.UUID) error {
	return plataforma.Executar(ctx, service.ExcluirVinculoAlunoResponsavel(alunoID, responsavelID))
}

type alunosHandler struct {
	useCases  AlunoUseCases
	templates *template.Template
}

type alunoFormValues struct {
	ID             string
	InstituicaoID  string
	Nome           string
	NomeSocial     string
	CPF            string
	RG             string
	DataNascimento string
	Email          string
	Telefone       string
	Endereco       string
	Cidade         string
	UF             string
}

type alunoFormPage struct {
	Instituicoes []model.InstituicaoEnsino
	Values       alunoFormValues
	Erro         string
}

type responsavelFormValues struct {
	ID       string
	Nome     string
	CPF      string
	Email    string
	Telefone string
	Endereco string
}

type responsavelFormPage struct {
	Values responsavelFormValues
	Erro   string
}

type alunoDetailPage struct {
	Aluno                model.Aluno
	Vinculos             []vinculoResponsavelPage
	Responsaveis         []model.Responsavel
	Erro                 string
	ResponsavelID        string
	Parentesco           string
	ResponsavelPrincipal bool
}

type vinculoResponsavelPage struct {
	Vinculo model.AlunoResponsavel
	Nome    string
}

func NewAlunosHandler(useCases AlunoUseCases) (http.Handler, error) {
	if useCases == nil {
		return nil, errors.New("serviços de aluno são obrigatórios")
	}
	templates, err := template.ParseFS(templateFiles,
		"templates/navigation.html",
		"templates/alunos.html",
		"templates/aluno_form.html",
		"templates/aluno_detalhe.html",
		"templates/responsaveis.html",
		"templates/responsavel_form.html",
	)
	if err != nil {
		return nil, fmt.Errorf("falha ao carregar templates de alunos: %w", err)
	}
	handler := &alunosHandler{useCases: useCases, templates: templates}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /alunos", handler.listarAlunos)
	mux.HandleFunc("GET /alunos/novo", handler.novoAluno)
	mux.HandleFunc("POST /alunos", handler.criarAluno)
	mux.HandleFunc("GET /alunos/{id}", handler.detalharAluno)
	mux.HandleFunc("GET /alunos/{id}/editar", handler.editarAluno)
	mux.HandleFunc("POST /alunos/{id}", handler.atualizarAluno)
	mux.HandleFunc("POST /alunos/{id}/inativar", handler.inativarAluno)
	mux.HandleFunc("POST /alunos/{id}/responsaveis", handler.criarVinculo)
	mux.HandleFunc("POST /alunos/{id}/responsaveis/{responsavel_id}", handler.atualizarVinculo)
	mux.HandleFunc("POST /alunos/{id}/responsaveis/{responsavel_id}/excluir", handler.excluirVinculo)
	mux.HandleFunc("GET /responsaveis", handler.listarResponsaveis)
	mux.HandleFunc("GET /responsaveis/novo", handler.novoResponsavel)
	mux.HandleFunc("POST /responsaveis", handler.criarResponsavel)
	mux.HandleFunc("GET /responsaveis/{id}/editar", handler.editarResponsavel)
	mux.HandleFunc("POST /responsaveis/{id}", handler.atualizarResponsavel)
	mux.HandleFunc("POST /responsaveis/{id}/excluir", handler.excluirResponsavel)
	return http.NewCrossOriginProtection().Handler(mux), nil
}

func (h *alunosHandler) listarAlunos(w http.ResponseWriter, r *http.Request) {
	alunos, err := h.useCases.ListarAlunos(r.Context())
	if err != nil {
		h.erroInterno(r, w, "falha ao listar alunos", err)
		return
	}
	h.render(w, http.StatusOK, "alunos.html", struct {
		Alunos []model.Aluno
	}{Alunos: alunos})
}

func (h *alunosHandler) novoAluno(w http.ResponseWriter, r *http.Request) {
	h.renderFormularioAluno(w, r, http.StatusOK, alunoFormValues{}, "")
}

func (h *alunosHandler) criarAluno(w http.ResponseWriter, r *http.Request) {
	values, err := lerAlunoForm(r)
	if err != nil {
		h.renderFormularioAluno(w, r, http.StatusBadRequest, alunoFormValues{}, err.Error())
		return
	}
	aluno, err := montarAluno(values, uuid.Nil, model.StatusAlunoAtivo)
	if err != nil {
		h.renderFormularioAluno(w, r, http.StatusBadRequest, values, err.Error())
		return
	}
	if err := h.useCases.CriarAluno(r.Context(), &aluno); err != nil {
		if h.conflitoOuNaoEncontrado(w, err, "aluno", "Não foi possível salvar: CPF duplicado ou instituição inválida.") {
			return
		}
		h.erroInterno(r, w, "falha ao criar aluno", err)
		return
	}
	http.Redirect(w, r, "/alunos", http.StatusSeeOther)
}

func (h *alunosHandler) editarAluno(w http.ResponseWriter, r *http.Request) {
	id, ok := h.idDaRota(w, r)
	if !ok {
		return
	}
	aluno, err := h.useCases.BuscarAluno(r.Context(), id)
	if err != nil {
		h.responderErro(r, w, err, "falha ao buscar aluno")
		return
	}
	h.renderFormularioAluno(w, r, http.StatusOK, valoresAluno(aluno), "")
}

func (h *alunosHandler) atualizarAluno(w http.ResponseWriter, r *http.Request) {
	id, ok := h.idDaRota(w, r)
	if !ok {
		return
	}
	values, err := lerAlunoForm(r)
	if err != nil {
		h.renderFormularioAluno(w, r, http.StatusBadRequest, alunoFormValues{}, err.Error())
		return
	}
	atual, err := h.useCases.BuscarAluno(r.Context(), id)
	if err != nil {
		h.responderErro(r, w, err, "falha ao buscar aluno para edição")
		return
	}
	aluno, err := montarAluno(values, id, atual.Status)
	if err != nil {
		h.renderFormularioAluno(w, r, http.StatusBadRequest, values, err.Error())
		return
	}
	if err := h.useCases.AtualizarAluno(r.Context(), aluno); err != nil {
		if h.conflitoOuNaoEncontrado(w, err, "aluno", "Não foi possível salvar: CPF duplicado ou as matrículas atuais não permitem alterar a instituição.") {
			return
		}
		h.erroInterno(r, w, "falha ao atualizar aluno", err)
		return
	}
	http.Redirect(w, r, "/alunos/"+id.String(), http.StatusSeeOther)
}

func (h *alunosHandler) inativarAluno(w http.ResponseWriter, r *http.Request) {
	id, ok := h.idDaRota(w, r)
	if !ok {
		return
	}
	if err := h.useCases.InativarAluno(r.Context(), id); err != nil {
		if errors.Is(err, domain.ErrAlunoComMatriculasAtivas) {
			http.Error(w, "Cancele ou conclua as matrículas ativas antes de inativar o aluno.", http.StatusConflict)
			return
		}
		h.responderErro(r, w, err, "falha ao inativar aluno")
		return
	}
	http.Redirect(w, r, "/alunos", http.StatusSeeOther)
}

func (h *alunosHandler) detalharAluno(w http.ResponseWriter, r *http.Request) {
	id, ok := h.idDaRota(w, r)
	if !ok {
		return
	}
	aluno, err := h.useCases.BuscarAluno(r.Context(), id)
	if err != nil {
		h.responderErro(r, w, err, "falha ao buscar aluno")
		return
	}
	vinculos, err := h.useCases.ListarVinculos(r.Context(), id)
	if err != nil {
		h.erroInterno(r, w, "falha ao listar responsáveis do aluno", err)
		return
	}
	responsaveis, err := h.useCases.ListarResponsaveis(r.Context())
	if err != nil {
		h.erroInterno(r, w, "falha ao listar responsáveis disponíveis", err)
		return
	}
	nomes := make(map[uuid.UUID]string, len(responsaveis))
	for _, responsavel := range responsaveis {
		nomes[responsavel.ID] = responsavel.Nome
	}
	vinculosPagina := make([]vinculoResponsavelPage, 0, len(vinculos))
	for _, vinculo := range vinculos {
		vinculosPagina = append(vinculosPagina, vinculoResponsavelPage{
			Vinculo: vinculo, Nome: nomes[vinculo.ResponsavelID],
		})
	}
	h.render(w, http.StatusOK, "aluno_detalhe.html", alunoDetailPage{
		Aluno: aluno, Vinculos: vinculosPagina,
		Responsaveis: responsaveisDisponiveis(responsaveis, vinculos),
	})
}

func (h *alunosHandler) criarVinculo(w http.ResponseWriter, r *http.Request) {
	alunoID, ok := h.idDaRota(w, r)
	if !ok {
		return
	}
	responsavelID, err := uuid.Parse(strings.TrimSpace(r.FormValue("responsavel_id")))
	if err != nil || responsavelID == uuid.Nil {
		h.renderErroDetalheAluno(w, r, alunoID, http.StatusBadRequest, "Selecione um responsável válido.")
		return
	}
	vinculo := model.AlunoResponsavel{
		AlunoID: alunoID, ResponsavelID: responsavelID,
		Parentesco: strings.TrimSpace(r.FormValue("parentesco")),
		Principal:  r.FormValue("principal") == "true",
	}
	if err := domain.ValidarVinculoAlunoResponsavel(vinculo); err != nil {
		h.renderErroDetalheAluno(w, r, alunoID, http.StatusBadRequest, err.Error())
		return
	}
	if err := h.useCases.CriarVinculo(r.Context(), vinculo); err != nil {
		if h.conflitoOuNaoEncontrado(w, err, "vínculo", "Não foi possível vincular: verifique o aluno e o responsável selecionados.") {
			return
		}
		h.erroInterno(r, w, "falha ao vincular responsável ao aluno", err)
		return
	}
	http.Redirect(w, r, "/alunos/"+alunoID.String(), http.StatusSeeOther)
}

func (h *alunosHandler) atualizarVinculo(w http.ResponseWriter, r *http.Request) {
	alunoID, ok := h.idDaRota(w, r)
	if !ok {
		return
	}
	responsavelID, err := uuid.Parse(r.PathValue("responsavel_id"))
	if err != nil || responsavelID == uuid.Nil {
		http.Error(w, "Identificador de responsável inválido.", http.StatusBadRequest)
		return
	}
	vinculo := model.AlunoResponsavel{
		AlunoID: alunoID, ResponsavelID: responsavelID,
		Parentesco: strings.TrimSpace(r.FormValue("parentesco")),
		Principal:  r.FormValue("principal") == "true",
	}
	if err := domain.ValidarVinculoAlunoResponsavel(vinculo); err != nil {
		h.renderErroDetalheAluno(w, r, alunoID, http.StatusBadRequest, err.Error())
		return
	}
	if err := h.useCases.AtualizarVinculo(r.Context(), vinculo); err != nil {
		h.responderErro(r, w, err, "falha ao atualizar vínculo aluno-responsável")
		return
	}
	http.Redirect(w, r, "/alunos/"+alunoID.String(), http.StatusSeeOther)
}

func (h *alunosHandler) excluirVinculo(w http.ResponseWriter, r *http.Request) {
	alunoID, ok := h.idDaRota(w, r)
	if !ok {
		return
	}
	responsavelID, err := uuid.Parse(r.PathValue("responsavel_id"))
	if err != nil || responsavelID == uuid.Nil {
		http.Error(w, "Identificador de responsável inválido.", http.StatusBadRequest)
		return
	}
	if err := h.useCases.ExcluirVinculo(r.Context(), alunoID, responsavelID); err != nil {
		h.responderErro(r, w, err, "falha ao remover vínculo aluno-responsável")
		return
	}
	http.Redirect(w, r, "/alunos/"+alunoID.String(), http.StatusSeeOther)
}

func (h *alunosHandler) listarResponsaveis(w http.ResponseWriter, r *http.Request) {
	responsaveis, err := h.useCases.ListarResponsaveis(r.Context())
	if err != nil {
		h.erroInterno(r, w, "falha ao listar responsáveis", err)
		return
	}
	h.render(w, http.StatusOK, "responsaveis.html", struct {
		Responsaveis []model.Responsavel
	}{Responsaveis: responsaveis})
}

func (h *alunosHandler) novoResponsavel(w http.ResponseWriter, r *http.Request) {
	h.renderResponsavelForm(w, http.StatusOK, responsavelFormValues{}, "")
}

func (h *alunosHandler) criarResponsavel(w http.ResponseWriter, r *http.Request) {
	values := lerResponsavelForm(r)
	responsavel := montarResponsavel(values, uuid.Nil)
	if err := domain.ValidarResponsavel(responsavel); err != nil {
		h.renderResponsavelForm(w, http.StatusBadRequest, values, err.Error())
		return
	}
	if err := h.useCases.CriarResponsavel(r.Context(), &responsavel); err != nil {
		if h.conflitoOuNaoEncontrado(w, err, "responsável", "Não foi possível salvar: CPF duplicado.") {
			return
		}
		h.erroInterno(r, w, "falha ao criar responsável", err)
		return
	}
	http.Redirect(w, r, "/responsaveis", http.StatusSeeOther)
}

func (h *alunosHandler) editarResponsavel(w http.ResponseWriter, r *http.Request) {
	id, ok := h.idDaRota(w, r)
	if !ok {
		return
	}
	responsavel, err := h.useCases.BuscarResponsavel(r.Context(), id)
	if err != nil {
		h.responderErro(r, w, err, "falha ao buscar responsável")
		return
	}
	h.renderResponsavelForm(w, http.StatusOK, valoresResponsavel(responsavel), "")
}

func (h *alunosHandler) atualizarResponsavel(w http.ResponseWriter, r *http.Request) {
	id, ok := h.idDaRota(w, r)
	if !ok {
		return
	}
	values := lerResponsavelForm(r)
	responsavel := montarResponsavel(values, id)
	if err := domain.ValidarResponsavel(responsavel); err != nil {
		h.renderResponsavelForm(w, http.StatusBadRequest, values, err.Error())
		return
	}
	if err := h.useCases.AtualizarResponsavel(r.Context(), responsavel); err != nil {
		if h.conflitoOuNaoEncontrado(w, err, "responsável", "Não foi possível salvar: CPF duplicado.") {
			return
		}
		h.erroInterno(r, w, "falha ao atualizar responsável", err)
		return
	}
	http.Redirect(w, r, "/responsaveis", http.StatusSeeOther)
}

func (h *alunosHandler) excluirResponsavel(w http.ResponseWriter, r *http.Request) {
	id, ok := h.idDaRota(w, r)
	if !ok {
		return
	}
	if err := h.useCases.ExcluirResponsavel(r.Context(), id); err != nil {
		if errors.Is(err, domain.ErrResponsavelComVinculos) {
			http.Error(w, "Remova os vínculos com alunos antes de excluir o responsável.", http.StatusConflict)
			return
		}
		h.responderErro(r, w, err, "falha ao excluir responsável")
		return
	}
	http.Redirect(w, r, "/responsaveis", http.StatusSeeOther)
}

func (h *alunosHandler) renderFormularioAluno(
	w http.ResponseWriter,
	r *http.Request,
	status int,
	values alunoFormValues,
	mensagem string,
) {
	instituicoes, err := h.useCases.ListarInstituicoes(r.Context())
	if err != nil {
		h.erroInterno(r, w, "falha ao carregar instituições", err)
		return
	}
	h.render(w, status, "aluno_form.html", alunoFormPage{
		Instituicoes: instituicoes, Values: values, Erro: mensagem,
	})
}

func (h *alunosHandler) renderResponsavelForm(
	w http.ResponseWriter,
	status int,
	values responsavelFormValues,
	mensagem string,
) {
	h.render(w, status, "responsavel_form.html", responsavelFormPage{
		Values: values, Erro: mensagem,
	})
}

func (h *alunosHandler) renderErroDetalheAluno(
	w http.ResponseWriter,
	r *http.Request,
	alunoID uuid.UUID,
	status int,
	mensagem string,
) {
	aluno, err := h.useCases.BuscarAluno(r.Context(), alunoID)
	if err != nil {
		h.responderErro(r, w, err, "falha ao buscar aluno")
		return
	}
	vinculos, err := h.useCases.ListarVinculos(r.Context(), alunoID)
	if err != nil {
		h.erroInterno(r, w, "falha ao listar vínculos", err)
		return
	}
	responsaveis, err := h.useCases.ListarResponsaveis(r.Context())
	if err != nil {
		h.erroInterno(r, w, "falha ao listar responsáveis", err)
		return
	}
	nomes := make(map[uuid.UUID]string, len(responsaveis))
	for _, responsavel := range responsaveis {
		nomes[responsavel.ID] = responsavel.Nome
	}
	vinculosPagina := make([]vinculoResponsavelPage, 0, len(vinculos))
	for _, vinculo := range vinculos {
		vinculosPagina = append(vinculosPagina, vinculoResponsavelPage{
			Vinculo: vinculo, Nome: nomes[vinculo.ResponsavelID],
		})
	}
	h.render(w, status, "aluno_detalhe.html", alunoDetailPage{
		Aluno: aluno, Vinculos: vinculosPagina,
		Responsaveis: responsaveisDisponiveis(responsaveis, vinculos), Erro: mensagem,
		ResponsavelID: r.FormValue("responsavel_id"), Parentesco: r.FormValue("parentesco"),
		ResponsavelPrincipal: r.FormValue("principal") == "true",
	})
}

func responsaveisDisponiveis(
	responsaveis []model.Responsavel,
	vinculos []model.AlunoResponsavel,
) []model.Responsavel {
	vinculados := make(map[uuid.UUID]struct{}, len(vinculos))
	for _, vinculo := range vinculos {
		vinculados[vinculo.ResponsavelID] = struct{}{}
	}
	disponiveis := make([]model.Responsavel, 0, len(responsaveis))
	for _, responsavel := range responsaveis {
		if _, jaVinculado := vinculados[responsavel.ID]; !jaVinculado {
			disponiveis = append(disponiveis, responsavel)
		}
	}
	return disponiveis
}

func (h *alunosHandler) idDaRota(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil || id == uuid.Nil {
		http.Error(w, "Identificador inválido.", http.StatusBadRequest)
		return uuid.Nil, false
	}
	return id, true
}

func (h *alunosHandler) conflitoOuNaoEncontrado(
	w http.ResponseWriter,
	err error,
	entidade string,
	mensagem string,
) bool {
	if errors.Is(err, sql.ErrNoRows) {
		http.Error(w, entidade+" não encontrado.", http.StatusNotFound)
		return true
	}
	if errors.Is(err, domain.ErrInstituicaoMatriculaIncompativel) {
		http.Error(w, "A instituição não pode ser alterada enquanto houver matrículas ativas em outra instituição.", http.StatusConflict)
		return true
	}
	var erroPostgres *pq.Error
	if errors.As(err, &erroPostgres) && (erroPostgres.Code == "23505" || erroPostgres.Code == "23503") {
		http.Error(w, mensagem, http.StatusConflict)
		return true
	}
	return false
}

func (h *alunosHandler) responderErro(r *http.Request, w http.ResponseWriter, err error, contexto string) {
	if errors.Is(err, sql.ErrNoRows) {
		http.Error(w, "Cadastro não encontrado.", http.StatusNotFound)
		return
	}
	if errors.Is(err, domain.ErrAlunoComMatriculasAtivas) {
		http.Error(w, "Cancele ou conclua as matrículas ativas antes de inativar o aluno.", http.StatusConflict)
		return
	}
	h.erroInterno(r, w, contexto, err)
}

func (h *alunosHandler) erroInterno(r *http.Request, w http.ResponseWriter, contexto string, err error) {
	slog.ErrorContext(r.Context(), contexto, "path", r.URL.Path, "error", err)
	http.Error(w, "Não foi possível concluir a operação.", http.StatusInternalServerError)
}

func (h *alunosHandler) render(w http.ResponseWriter, status int, nome string, dados any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := h.templates.ExecuteTemplate(w, nome, dados); err != nil {
		slog.Error("falha ao renderizar página", "template", nome, "error", err)
	}
}

func lerAlunoForm(r *http.Request) (alunoFormValues, error) {
	if err := r.ParseForm(); err != nil {
		return alunoFormValues{}, errors.New("formulário inválido")
	}
	return alunoFormValues{
		InstituicaoID: strings.TrimSpace(r.FormValue("instituicao_id")),
		Nome:          strings.TrimSpace(r.FormValue("nome")), NomeSocial: strings.TrimSpace(r.FormValue("nome_social")),
		CPF: strings.TrimSpace(r.FormValue("cpf")), RG: strings.TrimSpace(r.FormValue("rg")),
		DataNascimento: strings.TrimSpace(r.FormValue("data_nascimento")),
		Email:          strings.TrimSpace(r.FormValue("email")), Telefone: strings.TrimSpace(r.FormValue("telefone")),
		Endereco: strings.TrimSpace(r.FormValue("endereco")), Cidade: strings.TrimSpace(r.FormValue("cidade")),
		UF: strings.TrimSpace(r.FormValue("uf")),
	}, nil
}

func montarAluno(values alunoFormValues, id uuid.UUID, status model.StatusAluno) (model.Aluno, error) {
	instituicaoID, err := uuid.Parse(values.InstituicaoID)
	if err != nil || instituicaoID == uuid.Nil {
		return model.Aluno{}, errors.New("selecione uma instituição válida")
	}
	dataNascimento, err := time.Parse("2006-01-02", values.DataNascimento)
	if err != nil {
		return model.Aluno{}, errors.New("informe uma data de nascimento válida")
	}
	aluno := model.Aluno{
		ID: id, InstituicaoID: instituicaoID, Nome: values.Nome, NomeSocial: values.NomeSocial,
		CPF: values.CPF, RG: values.RG, DataNascimento: dataNascimento, Email: values.Email,
		Telefone: values.Telefone, Endereco: values.Endereco, Cidade: values.Cidade, UF: values.UF,
		Status: status,
	}
	return aluno, domain.ValidarAluno(aluno)
}

func valoresAluno(aluno model.Aluno) alunoFormValues {
	return alunoFormValues{
		ID:            aluno.ID.String(),
		InstituicaoID: aluno.InstituicaoID.String(), Nome: aluno.Nome, NomeSocial: aluno.NomeSocial,
		CPF: aluno.CPF, RG: aluno.RG, DataNascimento: aluno.DataNascimento.Format("2006-01-02"),
		Email: aluno.Email, Telefone: aluno.Telefone, Endereco: aluno.Endereco,
		Cidade: aluno.Cidade, UF: aluno.UF,
	}
}

func lerResponsavelForm(r *http.Request) responsavelFormValues {
	return responsavelFormValues{
		Nome: strings.TrimSpace(r.FormValue("nome")), CPF: strings.TrimSpace(r.FormValue("cpf")),
		Email: strings.TrimSpace(r.FormValue("email")), Telefone: strings.TrimSpace(r.FormValue("telefone")),
		Endereco: strings.TrimSpace(r.FormValue("endereco")),
	}
}

func montarResponsavel(values responsavelFormValues, id uuid.UUID) model.Responsavel {
	return model.Responsavel{
		ID: id, Nome: values.Nome, CPF: values.CPF, Email: values.Email,
		Telefone: values.Telefone, Endereco: values.Endereco,
	}
}

func valoresResponsavel(responsavel model.Responsavel) responsavelFormValues {
	return responsavelFormValues{
		ID: responsavel.ID.String(), Nome: responsavel.Nome, CPF: responsavel.CPF, Email: responsavel.Email,
		Telefone: responsavel.Telefone, Endereco: responsavel.Endereco,
	}
}
