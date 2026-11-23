package web

import (
	"context"
	"database/sql"
	"embed"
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
)

//go:embed templates/*.html
var templateFiles embed.FS

type MatriculaUseCases interface {
	ListarMatriculas(context.Context) ([]model.Matricula, error)
	ListarMatriculasPorAluno(context.Context, uuid.UUID) ([]model.Matricula, error)
	BuscarMatricula(context.Context, uuid.UUID) (model.Matricula, error)
	ListarAlunosElegiveisMatricula(context.Context) ([]model.Aluno, error)
	ListarTurmasElegiveisMatricula(context.Context) ([]model.Turma, error)
	CriarMatricula(context.Context, *model.Matricula) error
	AtualizarMatricula(context.Context, model.Matricula) error
	CancelarMatricula(context.Context, uuid.UUID) error
	AtivarMatricula(context.Context, uuid.UUID) error
	TrancarMatricula(context.Context, uuid.UUID) error
	ConcluirMatricula(context.Context, uuid.UUID) error
}

type MatriculaService struct{}

func (MatriculaService) ListarMatriculas(ctx context.Context) ([]model.Matricula, error) {
	return service.ListarTodasMatriculas(ctx)
}

func (MatriculaService) ListarMatriculasPorAluno(ctx context.Context, alunoID uuid.UUID) ([]model.Matricula, error) {
	return service.ListarMatriculasPorAluno(ctx, alunoID)
}

func (MatriculaService) BuscarMatricula(ctx context.Context, id uuid.UUID) (model.Matricula, error) {
	return service.BuscarMatricula(ctx, id)
}

func (MatriculaService) ListarAlunosElegiveisMatricula(ctx context.Context) ([]model.Aluno, error) {
	return service.ListarAlunosElegiveisMatricula(ctx)
}

func (MatriculaService) ListarTurmasElegiveisMatricula(ctx context.Context) ([]model.Turma, error) {
	return service.ListarTurmasElegiveisMatricula(ctx)
}

func (MatriculaService) CriarMatricula(ctx context.Context, matricula *model.Matricula) error {
	return plataforma.Executar(ctx, service.CriarMatricula(matricula))
}

func (MatriculaService) AtualizarMatricula(ctx context.Context, matricula model.Matricula) error {
	return plataforma.Executar(ctx, service.AtualizarMatricula(matricula))
}

func (MatriculaService) CancelarMatricula(ctx context.Context, id uuid.UUID) error {
	return plataforma.Executar(ctx, service.CancelarMatricula(id))
}

func (MatriculaService) AtivarMatricula(ctx context.Context, id uuid.UUID) error {
	return plataforma.Executar(ctx, service.AtivarMatricula(id))
}

func (MatriculaService) TrancarMatricula(ctx context.Context, id uuid.UUID) error {
	return plataforma.Executar(ctx, service.TrancarMatricula(id))
}

func (MatriculaService) ConcluirMatricula(ctx context.Context, id uuid.UUID) error {
	return plataforma.Executar(ctx, service.ConcluirMatricula(id))
}

type matriculasHandler struct {
	useCases  MatriculaUseCases
	templates *template.Template
}

type listPage struct {
	Matriculas []model.Matricula
}

type matriculaDetailPage struct {
	Matricula model.Matricula
}

type matriculaEditValues struct {
	Numero        string
	DataMatricula string
	Observacao    string
}

type matriculaEditPage struct {
	Matricula model.Matricula
	Values    matriculaEditValues
	Erro      string
}

type formValues struct {
	AlunoID       string
	TurmaID       string
	Numero        string
	DataMatricula string
	Observacao    string
}

type formPage struct {
	Alunos []model.Aluno
	Turmas []model.Turma
	Values formValues
	Erro   string
}

func NewMatriculasHandler(useCases MatriculaUseCases) (http.Handler, error) {
	if useCases == nil {
		return nil, errors.New("serviços de matrícula são obrigatórios")
	}
	templates, err := template.ParseFS(templateFiles,
		"templates/home.html",
		"templates/navigation.html",
		"templates/matriculas.html",
		"templates/matricula_form.html",
		"templates/matricula_detalhe.html",
		"templates/matricula_editar.html",
	)
	if err != nil {
		return nil, fmt.Errorf("falha ao carregar templates web: %w", err)
	}
	handler := &matriculasHandler{useCases: useCases, templates: templates}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", handler.inicio)
	mux.HandleFunc("GET /matriculas", handler.listar)
	mux.HandleFunc("GET /matriculas/nova", handler.nova)
	mux.HandleFunc("POST /matriculas", handler.criar)
	mux.HandleFunc("GET /matriculas/{id}", handler.detalhar)
	mux.HandleFunc("GET /matriculas/{id}/editar", handler.editar)
	mux.HandleFunc("POST /matriculas/{id}", handler.atualizar)
	mux.HandleFunc("POST /matriculas/{id}/cancelar", handler.cancelar)
	mux.HandleFunc("POST /matriculas/{id}/ativar", handler.ativar)
	mux.HandleFunc("POST /matriculas/{id}/trancar", handler.trancar)
	mux.HandleFunc("POST /matriculas/{id}/concluir", handler.concluir)
	mux.HandleFunc("GET /alunos/{id}/matriculas", handler.historicoAluno)
	return http.NewCrossOriginProtection().Handler(mux), nil
}

func (h *matriculasHandler) inicio(w http.ResponseWriter, r *http.Request) {
	h.render(w, http.StatusOK, "home.html", nil)
}

func (h *matriculasHandler) listar(w http.ResponseWriter, r *http.Request) {
	matriculas, err := h.useCases.ListarMatriculas(r.Context())
	if err != nil {
		slog.ErrorContext(r.Context(), "falha ao listar matrículas", "error", err)
		http.Error(w, "Não foi possível carregar as matrículas.", http.StatusInternalServerError)
		return
	}
	h.render(w, http.StatusOK, "matriculas.html", listPage{Matriculas: matriculas})
}

func (h *matriculasHandler) historicoAluno(w http.ResponseWriter, r *http.Request) {
	alunoID, err := uuid.Parse(r.PathValue("id"))
	if err != nil || alunoID == uuid.Nil {
		http.Error(w, "Identificador de aluno inválido.", http.StatusBadRequest)
		return
	}
	matriculas, err := h.useCases.ListarMatriculasPorAluno(r.Context(), alunoID)
	if err != nil {
		slog.ErrorContext(r.Context(), "falha ao listar histórico de matrículas", "aluno_id", alunoID, "error", err)
		http.Error(w, "Não foi possível carregar o histórico de matrículas.", http.StatusInternalServerError)
		return
	}
	h.render(w, http.StatusOK, "matriculas.html", listPage{Matriculas: matriculas})
}

func (h *matriculasHandler) detalhar(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil || id == uuid.Nil {
		http.Error(w, "Identificador de matrícula inválido.", http.StatusBadRequest)
		return
	}
	matricula, err := h.useCases.BuscarMatricula(r.Context(), id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "Matrícula não encontrada.", http.StatusNotFound)
			return
		}
		slog.ErrorContext(r.Context(), "falha ao buscar matrícula", "matricula_id", id, "error", err)
		http.Error(w, "Não foi possível carregar a matrícula.", http.StatusInternalServerError)
		return
	}
	h.render(w, http.StatusOK, "matricula_detalhe.html", matriculaDetailPage{Matricula: matricula})
}

func (h *matriculasHandler) editar(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil || id == uuid.Nil {
		http.Error(w, "Identificador de matrícula inválido.", http.StatusBadRequest)
		return
	}
	matricula, err := h.useCases.BuscarMatricula(r.Context(), id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "Matrícula não encontrada.", http.StatusNotFound)
			return
		}
		slog.ErrorContext(r.Context(), "falha ao buscar matrícula para edição", "matricula_id", id, "error", err)
		http.Error(w, "Não foi possível carregar a matrícula.", http.StatusInternalServerError)
		return
	}
	h.renderEdicao(w, http.StatusOK, matricula, valoresEdicaoMatricula(matricula), "")
}

func (h *matriculasHandler) atualizar(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil || id == uuid.Nil {
		http.Error(w, "Identificador de matrícula inválido.", http.StatusBadRequest)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulário inválido.", http.StatusBadRequest)
		return
	}
	matricula, err := h.useCases.BuscarMatricula(r.Context(), id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "Matrícula não encontrada.", http.StatusNotFound)
			return
		}
		slog.ErrorContext(r.Context(), "falha ao buscar matrícula para atualização", "matricula_id", id, "error", err)
		http.Error(w, "Não foi possível carregar a matrícula.", http.StatusInternalServerError)
		return
	}
	values := matriculaEditValues{
		Numero:        strings.TrimSpace(r.FormValue("numero")),
		DataMatricula: strings.TrimSpace(r.FormValue("data_matricula")),
		Observacao:    r.FormValue("observacao"),
	}
	dataMatricula, err := time.Parse("2006-01-02", values.DataMatricula)
	if err != nil {
		h.renderEdicao(w, http.StatusBadRequest, matricula, values, "Informe uma data de matrícula válida.")
		return
	}
	matricula.Numero = values.Numero
	matricula.DataMatricula = dataMatricula
	matricula.Observacao = values.Observacao
	if err := domain.ValidarMatricula(matricula); err != nil {
		h.renderEdicao(w, http.StatusBadRequest, matricula, values, err.Error())
		return
	}
	if err := h.useCases.AtualizarMatricula(r.Context(), matricula); err != nil {
		if status, mensagem, conhecido := erroMatriculaFormulario(err); conhecido {
			h.renderEdicao(w, status, matricula, values, mensagem)
			return
		}
		slog.ErrorContext(r.Context(), "falha ao atualizar matrícula", "matricula_id", id, "error", err)
		http.Error(w, "Não foi possível atualizar a matrícula.", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/matriculas/"+id.String(), http.StatusSeeOther)
}

func valoresEdicaoMatricula(matricula model.Matricula) matriculaEditValues {
	return matriculaEditValues{
		Numero: matricula.Numero, DataMatricula: matricula.DataMatricula.Format("2006-01-02"),
		Observacao: matricula.Observacao,
	}
}

func (h *matriculasHandler) renderEdicao(
	w http.ResponseWriter,
	status int,
	matricula model.Matricula,
	values matriculaEditValues,
	mensagem string,
) {
	h.render(w, status, "matricula_editar.html", matriculaEditPage{
		Matricula: matricula, Values: values, Erro: mensagem,
	})
}

func (h *matriculasHandler) nova(w http.ResponseWriter, r *http.Request) {
	page, err := h.carregarFormulario(r.Context(), formValues{})
	if err != nil {
		slog.ErrorContext(r.Context(), "falha ao preparar formulário de matrícula", "error", err)
		http.Error(w, "Não foi possível carregar o formulário.", http.StatusInternalServerError)
		return
	}
	h.render(w, http.StatusOK, "matricula_form.html", page)
}

func (h *matriculasHandler) criar(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulário inválido.", http.StatusBadRequest)
		return
	}
	values := formValues{
		AlunoID:       r.FormValue("aluno_id"),
		TurmaID:       r.FormValue("turma_id"),
		Numero:        r.FormValue("numero"),
		DataMatricula: r.FormValue("data_matricula"),
		Observacao:    r.FormValue("observacao"),
	}
	matricula, err := parseMatriculaForm(values)
	if err != nil {
		h.renderFormularioComErro(w, r, values, err.Error())
		return
	}
	if err := domain.ValidarMatricula(matricula); err != nil {
		h.renderFormularioComErro(w, r, values, err.Error())
		return
	}
	if err := h.useCases.CriarMatricula(r.Context(), &matricula); err != nil {
		if status, mensagem, conhecido := erroMatriculaFormulario(err); conhecido {
			h.renderFormularioComStatus(w, r, values, status, mensagem)
			return
		}
		slog.ErrorContext(r.Context(), "falha ao criar matrícula", "error", err)
		http.Error(w, "Não foi possível criar a matrícula.", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/matriculas", http.StatusSeeOther)
}

func (h *matriculasHandler) cancelar(w http.ResponseWriter, r *http.Request) {
	h.alterarStatus(w, r, "cancelar")
}

func (h *matriculasHandler) trancar(w http.ResponseWriter, r *http.Request) {
	h.alterarStatus(w, r, "trancar")
}

func (h *matriculasHandler) concluir(w http.ResponseWriter, r *http.Request) {
	h.alterarStatus(w, r, "concluir")
}

func (h *matriculasHandler) alterarStatus(w http.ResponseWriter, r *http.Request, acao string) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil || id == uuid.Nil {
		http.Error(w, "Identificador de matrícula inválido.", http.StatusBadRequest)
		return
	}
	var errAcao error
	switch acao {
	case "cancelar":
		errAcao = h.useCases.CancelarMatricula(r.Context(), id)
	case "trancar":
		errAcao = h.useCases.TrancarMatricula(r.Context(), id)
	case "concluir":
		errAcao = h.useCases.ConcluirMatricula(r.Context(), id)
	}
	if errAcao != nil {
		if errors.Is(errAcao, sql.ErrNoRows) {
			http.Error(w, "Matrícula não encontrada.", http.StatusNotFound)
			return
		}
		if errors.Is(errAcao, domain.ErrMatriculaDataFutura) {
			http.Error(w, "Uma matrícula com data futura ainda não pode ser concluída.", http.StatusConflict)
			return
		}
		if errors.Is(errAcao, domain.ErrTransicaoMatriculaInvalida) {
			http.Error(w, "A matrícula não permite essa transição de status.", http.StatusConflict)
			return
		}
		slog.ErrorContext(r.Context(), "falha ao alterar status da matrícula",
			"acao", acao, "matricula_id", id, "error", errAcao)
		http.Error(w, "Não foi possível alterar o status da matrícula.", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/matriculas", http.StatusSeeOther)
}

func (h *matriculasHandler) ativar(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil || id == uuid.Nil {
		http.Error(w, "Identificador de matrícula inválido.", http.StatusBadRequest)
		return
	}
	if err := h.useCases.AtivarMatricula(r.Context(), id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "Matrícula não encontrada.", http.StatusNotFound)
			return
		}
		if errors.Is(err, domain.ErrMatriculaNaoAtivavel) {
			http.Error(w, "Somente matrículas canceladas ou trancadas podem ser ativadas.", http.StatusConflict)
			return
		}
		switch {
		case errors.Is(err, domain.ErrAlunoMatriculaInativo):
			http.Error(w, "Reative o aluno antes de reativar a matrícula.", http.StatusConflict)
			return
		case errors.Is(err, domain.ErrTurmaMatriculaInativa):
			http.Error(w, "A turma precisa estar ativa para reativar a matrícula.", http.StatusConflict)
			return
		case errors.Is(err, domain.ErrInstituicaoMatriculaIncompativel):
			http.Error(w, "Aluno e turma devem pertencer à mesma instituição.", http.StatusConflict)
			return
		}
		slog.ErrorContext(r.Context(), "falha ao ativar matrícula", "matricula_id", id, "error", err)
		http.Error(w, "Não foi possível ativar a matrícula.", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/matriculas", http.StatusSeeOther)
}

func (h *matriculasHandler) carregarFormulario(ctx context.Context, values formValues) (formPage, error) {
	alunos, err := h.useCases.ListarAlunosElegiveisMatricula(ctx)
	if err != nil {
		return formPage{}, fmt.Errorf("falha ao listar alunos: %w", err)
	}
	turmas, err := h.useCases.ListarTurmasElegiveisMatricula(ctx)
	if err != nil {
		return formPage{}, fmt.Errorf("falha ao listar turmas: %w", err)
	}
	return formPage{Alunos: alunos, Turmas: turmas, Values: values}, nil
}

func (h *matriculasHandler) renderFormularioComErro(w http.ResponseWriter, r *http.Request, values formValues, mensagem string) {
	h.renderFormularioComStatus(w, r, values, http.StatusBadRequest, mensagem)
}

func (h *matriculasHandler) renderFormularioComStatus(
	w http.ResponseWriter,
	r *http.Request,
	values formValues,
	status int,
	mensagem string,
) {
	page, err := h.carregarFormulario(r.Context(), values)
	if err != nil {
		slog.ErrorContext(r.Context(), "falha ao recarregar formulário de matrícula", "error", err)
		http.Error(w, "Não foi possível carregar o formulário.", http.StatusInternalServerError)
		return
	}
	page.Erro = mensagem
	h.render(w, status, "matricula_form.html", page)
}

func erroMatriculaFormulario(err error) (int, string, bool) {
	switch {
	case errors.Is(err, domain.ErrAlunoMatriculaInativo):
		return http.StatusBadRequest, "Somente alunos ativos podem ser matriculados.", true
	case errors.Is(err, domain.ErrTurmaMatriculaInativa):
		return http.StatusBadRequest, "Somente turmas ativas podem receber matrículas.", true
	case errors.Is(err, domain.ErrInstituicaoMatriculaIncompativel):
		return http.StatusBadRequest, "Aluno e turma devem pertencer à mesma instituição.", true
	case errors.Is(err, domain.ErrMatriculaDuplicada):
		return http.StatusConflict, "Este aluno já possui matrícula nesta turma.", true
	case errors.Is(err, domain.ErrNumeroMatriculaDuplicado):
		return http.StatusConflict, "Já existe matrícula com este número nesta turma.", true
	case errors.Is(err, domain.ErrTransicaoMatriculaInvalida):
		return http.StatusConflict, "O status não permite esta alteração.", true
	case errors.Is(err, domain.ErrMatriculaDataFutura):
		return http.StatusConflict, "Uma matrícula com data futura ainda não pode ser concluída.", true
	case errors.Is(err, sql.ErrNoRows):
		return http.StatusBadRequest, "Aluno ou turma selecionados não foram encontrados.", true
	default:
		return 0, "", false
	}
}

func (h *matriculasHandler) render(w http.ResponseWriter, status int, nome string, dados any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := h.templates.ExecuteTemplate(w, nome, dados); err != nil {
		slog.Error("falha ao renderizar página", "template", nome, "error", err)
	}
}

func parseMatriculaForm(values formValues) (model.Matricula, error) {
	alunoID, err := uuid.Parse(values.AlunoID)
	if err != nil {
		return model.Matricula{}, errors.New("selecione um aluno válido")
	}
	turmaID, err := uuid.Parse(values.TurmaID)
	if err != nil {
		return model.Matricula{}, errors.New("selecione uma turma válida")
	}
	dataMatricula, err := time.Parse("2006-01-02", values.DataMatricula)
	if err != nil {
		return model.Matricula{}, errors.New("informe uma data de matrícula válida")
	}
	return model.Matricula{
		AlunoID:       alunoID,
		TurmaID:       turmaID,
		Numero:        values.Numero,
		DataMatricula: dataMatricula,
		Status:        model.StatusMatriculaAtiva,
		Observacao:    values.Observacao,
	}, nil
}
