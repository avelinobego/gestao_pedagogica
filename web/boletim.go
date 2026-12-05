package web

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"html/template"
	"log/slog"
	"net/http"

	"github.com/avelinobego/gestao_pedagogica/model"
	"github.com/avelinobego/gestao_pedagogica/service"
	"github.com/google/uuid"
)

type BoletimUseCases interface {
	ListarTurmas(context.Context, model.Usuario) ([]model.Turma, error)
	ListarBoletins(context.Context, model.Usuario, uuid.UUID) ([]model.BoletimAluno, error)
}

type BoletimService struct{}

func (BoletimService) ListarTurmas(ctx context.Context, usuario model.Usuario) ([]model.Turma, error) {
	return service.ListarTurmasBoletim(ctx, usuario)
}

func (BoletimService) ListarBoletins(ctx context.Context, usuario model.Usuario, turmaID uuid.UUID) ([]model.BoletimAluno, error) {
	return service.ListarBoletinsTurma(ctx, usuario, turmaID)
}

type boletimHandler struct {
	useCases  BoletimUseCases
	templates *template.Template
}

type boletimListPage struct {
	Turmas    []model.Turma
	Boletins  []model.BoletimAluno
	TurmaID   uuid.UUID
	TurmaNome string
}

func NewBoletimHandler(useCases BoletimUseCases) (http.Handler, error) {
	if useCases == nil {
		return nil, errors.New("serviços de boletim são obrigatórios")
	}
	templates, err := template.New("boletim").Funcs(template.FuncMap{
		"notaDecimal": formatarNotaTexto,
		"notaOpcional": func(valor *int) string {
			if valor == nil {
				return "—"
			}
			return formatarNotaTexto(*valor)
		},
		"percentual": func(valor int) string {
			return fmt.Sprintf("%d,%02d%%", valor/100, valor%100)
		},
		"percentualOpcional": func(valor *int) string {
			if valor == nil {
				return "—"
			}
			return fmt.Sprintf("%d,%02d%%", *valor/100, *valor%100)
		},
		"statusTexto": statusAvaliacaoTexto,
	}).ParseFS(
		templateFiles,
		"templates/navigation.html",
		"templates/boletim.html",
	)
	if err != nil {
		return nil, fmt.Errorf("falha ao carregar template de boletim: %w", err)
	}
	handler := &boletimHandler{useCases: useCases, templates: templates}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /boletins", handler.listar)
	mux.HandleFunc("GET /boletins/turmas/{id}", handler.turma)
	return mux, nil
}

func statusAvaliacaoTexto(status model.StatusAvaliacao) string {
	switch status {
	case model.StatusAprovado:
		return "Aprovado"
	case model.StatusReprovado:
		return "Reprovado"
	case model.StatusRecuperacao:
		return "Em recuperação"
	default:
		return "Em andamento"
	}
}

func (h *boletimHandler) listar(w http.ResponseWriter, r *http.Request) {
	usuario, ok := UsuarioDaRequisicao(r.Context())
	if !ok {
		http.Error(w, "Sessão inválida.", http.StatusUnauthorized)
		return
	}
	turmas, err := h.useCases.ListarTurmas(r.Context(), usuario)
	if err != nil {
		slog.ErrorContext(r.Context(), "falha ao listar turmas para boletins", "error", err)
		http.Error(w, "Não foi possível carregar as turmas.", http.StatusInternalServerError)
		return
	}
	h.render(w, http.StatusOK, boletimListPage{Turmas: turmas})
}

func (h *boletimHandler) turma(w http.ResponseWriter, r *http.Request) {
	usuario, ok := UsuarioDaRequisicao(r.Context())
	if !ok {
		http.Error(w, "Sessão inválida.", http.StatusUnauthorized)
		return
	}
	turmaID, err := uuid.Parse(r.PathValue("id"))
	if err != nil || turmaID == uuid.Nil {
		http.Error(w, "Identificador de turma inválido.", http.StatusBadRequest)
		return
	}
	turmas, err := h.useCases.ListarTurmas(r.Context(), usuario)
	if err != nil {
		slog.ErrorContext(r.Context(), "falha ao listar turmas do boletim", "error", err)
		http.Error(w, "Não foi possível carregar as turmas.", http.StatusInternalServerError)
		return
	}
	page := boletimListPage{Turmas: turmas, TurmaID: turmaID}
	for _, turma := range turmas {
		if turma.ID == turmaID {
			page.TurmaNome = turma.Nome
			break
		}
	}
	if page.TurmaNome == "" {
		http.Error(w, "Turma não encontrada ou sem autorização.", http.StatusNotFound)
		return
	}
	page.Boletins, err = h.useCases.ListarBoletins(r.Context(), usuario, turmaID)
	if errors.Is(err, sql.ErrNoRows) {
		http.Error(w, "Turma não encontrada ou sem autorização.", http.StatusNotFound)
		return
	}
	if err != nil {
		slog.ErrorContext(r.Context(), "falha ao montar boletins da turma", "turma_id", turmaID, "error", err)
		http.Error(w, "Não foi possível carregar os boletins.", http.StatusInternalServerError)
		return
	}
	h.render(w, http.StatusOK, page)
}

func (h *boletimHandler) render(w http.ResponseWriter, status int, dados boletimListPage) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := h.templates.ExecuteTemplate(w, "boletim.html", dados); err != nil {
		slog.Error("falha ao renderizar boletins", "error", err)
	}
}
