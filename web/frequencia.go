package web

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"html/template"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/avelinobego/gestao_pedagogica/domain"
	"github.com/avelinobego/gestao_pedagogica/model"
	"github.com/avelinobego/gestao_pedagogica/service"
	"github.com/avelinobego/gestao_pedagogica/shared/plataforma"
	"github.com/google/uuid"
)

type FrequenciaUseCases interface {
	ListarTurmas(context.Context, model.Usuario) ([]model.Turma, error)
	ListarPeriodos(context.Context) ([]model.PeriodoLetivo, error)
	ListarResumos(context.Context, model.Usuario) ([]model.ResumoChamada, error)
	ListarAlunos(context.Context, model.Usuario, uuid.UUID, uuid.UUID, time.Time, int) ([]model.AlunoChamada, error)
	Registrar(context.Context, model.Frequencia, model.Usuario, []model.AlunoChamada) error
}

type FrequenciaService struct{}

func (FrequenciaService) ListarTurmas(ctx context.Context, usuario model.Usuario) ([]model.Turma, error) {
	return service.ListarTurmasFrequencia(ctx, usuario)
}

func (FrequenciaService) ListarPeriodos(ctx context.Context) ([]model.PeriodoLetivo, error) {
	return service.ListarPeriodosLetivos(ctx)
}

func (FrequenciaService) ListarResumos(ctx context.Context, usuario model.Usuario) ([]model.ResumoChamada, error) {
	return service.ListarResumosChamada(ctx, usuario)
}

func (FrequenciaService) ListarAlunos(ctx context.Context, usuario model.Usuario, turmaID, periodoID uuid.UUID, data time.Time, numeroAula int) ([]model.AlunoChamada, error) {
	return service.ListarAlunosChamada(ctx, usuario, turmaID, periodoID, data, numeroAula)
}

func (FrequenciaService) Registrar(ctx context.Context, chamada model.Frequencia, usuario model.Usuario, alunos []model.AlunoChamada) error {
	return plataforma.Executar(ctx, service.RegistrarChamada(chamada, usuario, alunos))
}

type frequenciaHandler struct {
	useCases  FrequenciaUseCases
	templates *template.Template
}

type frequenciaListPage struct {
	Turmas   []model.Turma
	Periodos []model.PeriodoLetivo
	Resumos  []model.ResumoChamada
}

type chamadaFormPage struct {
	Turmas     []model.Turma
	Periodos   []model.PeriodoLetivo
	TurmaID    uuid.UUID
	PeriodoID  uuid.UUID
	DataAula   string
	NumeroAula int
	Alunos     []model.AlunoChamada
	Erro       string
}

func NewFrequenciaHandler(useCases FrequenciaUseCases) (http.Handler, error) {
	if useCases == nil {
		return nil, errors.New("serviços de frequência são obrigatórios")
	}
	templates, err := template.ParseFS(
		templateFiles,
		"templates/navigation.html",
		"templates/frequencia.html",
		"templates/frequencia_form.html",
	)
	if err != nil {
		return nil, fmt.Errorf("falha ao carregar templates de frequência: %w", err)
	}
	handler := &frequenciaHandler{useCases: useCases, templates: templates}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /frequencia", handler.listar)
	mux.HandleFunc("GET /frequencia/nova", handler.nova)
	mux.HandleFunc("POST /frequencia", handler.registrar)
	return http.NewCrossOriginProtection().Handler(mux), nil
}

func (h *frequenciaHandler) listar(w http.ResponseWriter, r *http.Request) {
	usuario, ok := UsuarioDaRequisicao(r.Context())
	if !ok {
		http.Error(w, "Sessão inválida.", http.StatusUnauthorized)
		return
	}
	turmas, err := h.useCases.ListarTurmas(r.Context(), usuario)
	if err != nil {
		slog.ErrorContext(r.Context(), "falha ao listar turmas de frequência", "error", err)
		http.Error(w, "Não foi possível carregar as turmas.", http.StatusInternalServerError)
		return
	}
	periodos, err := h.useCases.ListarPeriodos(r.Context())
	if err != nil {
		slog.ErrorContext(r.Context(), "falha ao listar períodos de frequência", "error", err)
		http.Error(w, "Não foi possível carregar os períodos letivos.", http.StatusInternalServerError)
		return
	}
	resumos, err := h.useCases.ListarResumos(r.Context(), usuario)
	if err != nil {
		slog.ErrorContext(r.Context(), "falha ao listar chamadas", "error", err)
		http.Error(w, "Não foi possível carregar as chamadas.", http.StatusInternalServerError)
		return
	}
	h.render(w, http.StatusOK, "frequencia.html", frequenciaListPage{
		Turmas: turmas, Periodos: periodos, Resumos: resumos,
	})
}

func (h *frequenciaHandler) nova(w http.ResponseWriter, r *http.Request) {
	usuario, ok := UsuarioDaRequisicao(r.Context())
	if !ok {
		http.Error(w, "Sessão inválida.", http.StatusUnauthorized)
		return
	}
	turmas, err := h.useCases.ListarTurmas(r.Context(), usuario)
	if err != nil {
		slog.ErrorContext(r.Context(), "falha ao listar turmas para chamada", "error", err)
		http.Error(w, "Não foi possível carregar as turmas.", http.StatusInternalServerError)
		return
	}
	periodos, err := h.useCases.ListarPeriodos(r.Context())
	if err != nil {
		slog.ErrorContext(r.Context(), "falha ao listar períodos para chamada", "error", err)
		http.Error(w, "Não foi possível carregar os períodos.", http.StatusInternalServerError)
		return
	}
	page := chamadaFormPage{Turmas: turmas, Periodos: periodos}
	if raw := r.URL.Query().Get("turma_id"); raw != "" {
		page.TurmaID, err = uuid.Parse(raw)
		if err != nil || page.TurmaID == uuid.Nil {
			http.Error(w, "Identificador de turma inválido.", http.StatusBadRequest)
			return
		}
	}
	if raw := r.URL.Query().Get("periodo_letivo_id"); raw != "" {
		page.PeriodoID, err = uuid.Parse(raw)
		if err != nil || page.PeriodoID == uuid.Nil {
			http.Error(w, "Identificador de período inválido.", http.StatusBadRequest)
			return
		}
	}
	page.DataAula = r.URL.Query().Get("data_aula")
	if page.DataAula != "" {
		if _, err := time.Parse("2006-01-02", page.DataAula); err != nil {
			http.Error(w, "Data da aula inválida.", http.StatusBadRequest)
			return
		}
	}
	if raw := r.URL.Query().Get("numero_aula"); raw != "" {
		page.NumeroAula, err = strconv.Atoi(raw)
		if err != nil || page.NumeroAula <= 0 {
			http.Error(w, "Número da aula inválido.", http.StatusBadRequest)
			return
		}
	}
	if page.TurmaID != uuid.Nil && page.PeriodoID != uuid.Nil && page.DataAula != "" && page.NumeroAula > 0 {
		data, err := time.Parse("2006-01-02", page.DataAula)
		if err != nil {
			http.Error(w, "Data da aula inválida.", http.StatusBadRequest)
			return
		}
		data = time.Date(data.Year(), data.Month(), data.Day(), 0, 0, 0, 0, time.UTC)
		page.Alunos, err = h.useCases.ListarAlunos(r.Context(), usuario, page.TurmaID, page.PeriodoID, data, page.NumeroAula)
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "Turma não encontrada ou sem autorização.", http.StatusNotFound)
			return
		}
		if err != nil {
			slog.ErrorContext(r.Context(), "falha ao carregar alunos para chamada", "error", err)
			http.Error(w, "Não foi possível carregar os alunos da turma.", http.StatusInternalServerError)
			return
		}
	}
	h.render(w, http.StatusOK, "frequencia_form.html", page)
}

func (h *frequenciaHandler) registrar(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 256<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulário inválido.", http.StatusBadRequest)
		return
	}
	usuario, ok := UsuarioDaRequisicao(r.Context())
	if !ok {
		http.Error(w, "Sessão inválida.", http.StatusUnauthorized)
		return
	}
	turmaID, err := uuid.Parse(r.FormValue("turma_id"))
	if err != nil || turmaID == uuid.Nil {
		http.Error(w, "Identificador de turma inválido.", http.StatusBadRequest)
		return
	}
	periodoID, err := uuid.Parse(r.FormValue("periodo_letivo_id"))
	if err != nil || periodoID == uuid.Nil {
		http.Error(w, "Identificador de período inválido.", http.StatusBadRequest)
		return
	}
	data, err := time.Parse("2006-01-02", r.FormValue("data_aula"))
	if err != nil {
		http.Error(w, "Data da aula inválida.", http.StatusBadRequest)
		return
	}
	numeroAula, err := strconv.Atoi(r.FormValue("numero_aula"))
	if err != nil || numeroAula <= 0 {
		http.Error(w, "Número da aula inválido.", http.StatusBadRequest)
		return
	}
	data = time.Date(data.Year(), data.Month(), data.Day(), 0, 0, 0, 0, time.UTC)
	alunos := make([]model.AlunoChamada, 0, len(r.Form["aluno_id"]))
	for _, rawID := range r.Form["aluno_id"] {
		alunoID, err := uuid.Parse(rawID)
		if err != nil || alunoID == uuid.Nil {
			http.Error(w, "Identificador de aluno inválido.", http.StatusBadRequest)
			return
		}
		aluno := model.AlunoChamada{
			AlunoID:    alunoID,
			Situacao:   model.SituacaoFrequencia(r.FormValue("situacao_" + rawID)),
			Observacao: strings.TrimSpace(r.FormValue("observacao_" + rawID)),
		}
		if err := domain.ValidarAlunoChamada(aluno); err != nil {
			http.Error(w, fmt.Sprintf("Frequência de um aluno inválida: %s", err), http.StatusBadRequest)
			return
		}
		alunos = append(alunos, aluno)
	}
	chamada := model.Frequencia{
		TurmaID:         turmaID,
		PeriodoLetivoID: periodoID,
		DataAula:        data,
		NumeroAula:      numeroAula,
	}
	if err := h.useCases.Registrar(r.Context(), chamada, usuario, alunos); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "Turma não encontrada ou sem autorização.", http.StatusNotFound)
			return
		}
		slog.ErrorContext(r.Context(), "falha ao registrar chamada", "turma_id", turmaID, "error", err)
		http.Error(w, "Não foi possível registrar a chamada. Verifique a turma, período, data e alunos.", http.StatusBadRequest)
		return
	}
	http.Redirect(w, r, "/frequencia", http.StatusSeeOther)
}

func (h *frequenciaHandler) render(w http.ResponseWriter, status int, nome string, dados any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := h.templates.ExecuteTemplate(w, nome, dados); err != nil {
		slog.Error("falha ao renderizar página de frequência", "template", nome, "error", err)
	}
}
