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

type PoliticaAvaliacaoUseCases interface {
	ListarPoliticas(context.Context) ([]model.PoliticaAvaliacao, error)
	ListarInstituicoes(context.Context) ([]model.InstituicaoEnsino, error)
	ListarTurmas(context.Context) ([]model.Turma, error)
	ListarDisciplinas(context.Context) ([]model.Disciplina, error)
	ListarPeriodos(context.Context) ([]model.PeriodoLetivo, error)
	ListarAlunos(context.Context, uuid.UUID) ([]model.Aluno, error)
	CriarVersao(context.Context, *model.PoliticaAvaliacao, model.Usuario) error
	Ativar(context.Context, uuid.UUID, model.Usuario) error
	FecharAno(context.Context, uuid.UUID, int, model.Usuario) error
	RegistrarRecuperacao(context.Context, model.NotaRecuperacao, model.Usuario) error
}

type PoliticaAvaliacaoService struct{}

func (PoliticaAvaliacaoService) ListarPoliticas(ctx context.Context) ([]model.PoliticaAvaliacao, error) {
	return service.ListarPoliticasAvaliacao(ctx)
}

func (PoliticaAvaliacaoService) ListarInstituicoes(ctx context.Context) ([]model.InstituicaoEnsino, error) {
	return service.ListarTodasInstituicoes(ctx)
}

func (PoliticaAvaliacaoService) ListarTurmas(ctx context.Context) ([]model.Turma, error) {
	return service.ListarTodasTurmasAcademicas(ctx)
}

func (PoliticaAvaliacaoService) ListarDisciplinas(ctx context.Context) ([]model.Disciplina, error) {
	return service.ListarTodasDisciplinas(ctx)
}

func (PoliticaAvaliacaoService) ListarPeriodos(ctx context.Context) ([]model.PeriodoLetivo, error) {
	return service.ListarPeriodosLetivos(ctx)
}

func (PoliticaAvaliacaoService) ListarAlunos(ctx context.Context, turmaID uuid.UUID) ([]model.Aluno, error) {
	return service.ListarAlunosParaRecuperacao(ctx, turmaID)
}

func (PoliticaAvaliacaoService) CriarVersao(
	ctx context.Context,
	politica *model.PoliticaAvaliacao,
	usuario model.Usuario,
) error {
	return plataforma.Executar(ctx, service.CriarVersaoPoliticaAvaliacao(politica, usuario))
}

func (PoliticaAvaliacaoService) Ativar(ctx context.Context, id uuid.UUID, usuario model.Usuario) error {
	return plataforma.Executar(ctx, service.AtivarPoliticaAvaliacao(id, usuario))
}

func (PoliticaAvaliacaoService) FecharAno(
	ctx context.Context,
	instituicaoID uuid.UUID,
	ano int,
	usuario model.Usuario,
) error {
	return plataforma.Executar(ctx, service.FecharAnoLetivo(instituicaoID, ano, usuario))
}

func (PoliticaAvaliacaoService) RegistrarRecuperacao(
	ctx context.Context,
	nota model.NotaRecuperacao,
	usuario model.Usuario,
) error {
	return plataforma.Executar(ctx, service.RegistrarNotaRecuperacao(nota, usuario))
}

type politicaAvaliacaoHandler struct {
	useCases  PoliticaAvaliacaoUseCases
	templates *template.Template
}

type politicaListPage struct {
	Politicas    []model.PoliticaAvaliacao
	Instituicoes []model.InstituicaoEnsino
	Erro         string
}

type politicaFormPage struct {
	Instituicoes []model.InstituicaoEnsino
	Politica     model.PoliticaAvaliacao
	Erro         string
}

type recuperacaoFormPage struct {
	Turmas      []model.Turma
	Disciplinas []model.Disciplina
	Periodos    []model.PeriodoLetivo
	Alunos      []model.Aluno
	Nota        model.NotaRecuperacao
	Erro        string
}

func NewPoliticaAvaliacaoHandler(useCases PoliticaAvaliacaoUseCases) (http.Handler, error) {
	if useCases == nil {
		return nil, errors.New("serviços de políticas de avaliação são obrigatórios")
	}
	templates, err := template.New("politicas").Funcs(template.FuncMap{
		"notaInput": func(valor *int) string {
			if valor == nil {
				return ""
			}
			return fmt.Sprintf("%d.%02d", *valor/100, *valor%100)
		},
		"percentualInput": func(valor *int) string {
			if valor == nil {
				return ""
			}
			return fmt.Sprintf("%d.%02d", *valor/100, *valor%100)
		},
	}).ParseFS(
		templateFiles,
		"templates/navigation.html",
		"templates/politicas_avaliacao.html",
		"templates/politica_avaliacao_form.html",
		"templates/recuperacao_form.html",
	)
	if err != nil {
		return nil, fmt.Errorf("falha ao carregar templates de políticas de avaliação: %w", err)
	}
	handler := &politicaAvaliacaoHandler{useCases: useCases, templates: templates}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /politicas-avaliacao", handler.listar)
	mux.HandleFunc("GET /politicas-avaliacao/nova", handler.nova)
	mux.HandleFunc("POST /politicas-avaliacao", handler.criar)
	mux.HandleFunc("POST /politicas-avaliacao/{id}/ativar", handler.ativar)
	mux.HandleFunc("POST /politicas-avaliacao/fechar", handler.fechar)
	mux.HandleFunc("GET /recuperacoes/nova", handler.novaRecuperacao)
	mux.HandleFunc("POST /recuperacoes", handler.registrarRecuperacao)
	return http.NewCrossOriginProtection().Handler(mux), nil
}

func (h *politicaAvaliacaoHandler) listar(w http.ResponseWriter, r *http.Request) {
	usuario, ok := UsuarioDaRequisicao(r.Context())
	if !ok || usuario.Papel != model.PapelAdmin {
		http.Error(w, "Apenas administradores podem gerenciar políticas.", http.StatusForbidden)
		return
	}
	politicas, err := h.useCases.ListarPoliticas(r.Context())
	if err != nil {
		slog.ErrorContext(r.Context(), "falha ao listar políticas de avaliação", "error", err)
		http.Error(w, "Não foi possível carregar as políticas.", http.StatusInternalServerError)
		return
	}
	instituicoes, err := h.useCases.ListarInstituicoes(r.Context())
	if err != nil {
		slog.ErrorContext(r.Context(), "falha ao listar instituições para políticas", "error", err)
		http.Error(w, "Não foi possível carregar as instituições.", http.StatusInternalServerError)
		return
	}
	h.render(w, http.StatusOK, "politicas_avaliacao.html", politicaListPage{
		Politicas: politicas, Instituicoes: instituicoes,
	})
}

func (h *politicaAvaliacaoHandler) nova(w http.ResponseWriter, r *http.Request) {
	usuario, ok := UsuarioDaRequisicao(r.Context())
	if !ok || usuario.Papel != model.PapelAdmin {
		http.Error(w, "Apenas administradores podem gerenciar políticas.", http.StatusForbidden)
		return
	}
	instituicoes, err := h.useCases.ListarInstituicoes(r.Context())
	if err != nil {
		slog.ErrorContext(r.Context(), "falha ao preparar formulário da política", "error", err)
		http.Error(w, "Não foi possível carregar as instituições.", http.StatusInternalServerError)
		return
	}
	h.render(w, http.StatusOK, "politica_avaliacao_form.html", politicaFormPage{
		Instituicoes: instituicoes,
		Politica: model.PoliticaAvaliacao{
			AnoLetivo: time.Now().Year(),
			Status:    model.StatusPoliticaRascunho,
		},
	})
}

func (h *politicaAvaliacaoHandler) criar(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulário inválido.", http.StatusBadRequest)
		return
	}
	usuario, ok := UsuarioDaRequisicao(r.Context())
	if !ok || usuario.Papel != model.PapelAdmin {
		http.Error(w, "Apenas administradores podem gerenciar políticas.", http.StatusForbidden)
		return
	}
	page, err := h.carregarFormularioPolitica(r.Context())
	if err != nil {
		slog.ErrorContext(r.Context(), "falha ao carregar dados da política", "error", err)
		http.Error(w, "Não foi possível carregar as instituições.", http.StatusInternalServerError)
		return
	}
	politica, err := politicaDoFormulario(r)
	page.Politica = politica
	if err != nil {
		page.Erro = err.Error()
		h.render(w, http.StatusBadRequest, "politica_avaliacao_form.html", page)
		return
	}
	if err := h.useCases.CriarVersao(r.Context(), &page.Politica, usuario); err != nil {
		slog.ErrorContext(r.Context(), "falha ao criar versão da política", "error", err)
		page.Erro = "Não foi possível salvar o rascunho. Verifique a instituição, o ano e os critérios informados."
		h.render(w, http.StatusBadRequest, "politica_avaliacao_form.html", page)
		return
	}
	http.Redirect(w, r, "/politicas-avaliacao", http.StatusSeeOther)
}

func (h *politicaAvaliacaoHandler) ativar(w http.ResponseWriter, r *http.Request) {
	usuario, ok := UsuarioDaRequisicao(r.Context())
	if !ok || usuario.Papel != model.PapelAdmin {
		http.Error(w, "Apenas administradores podem ativar políticas.", http.StatusForbidden)
		return
	}
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil || id == uuid.Nil {
		http.Error(w, "Identificador de política inválido.", http.StatusBadRequest)
		return
	}
	if err := h.useCases.Ativar(r.Context(), id, usuario); err != nil {
		slog.ErrorContext(r.Context(), "falha ao ativar política de avaliação", "politica_id", id, "error", err)
		http.Error(w, "Não foi possível ativar a política. Complete e valide todos os critérios.", http.StatusBadRequest)
		return
	}
	http.Redirect(w, r, "/politicas-avaliacao", http.StatusSeeOther)
}

func (h *politicaAvaliacaoHandler) fechar(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulário inválido.", http.StatusBadRequest)
		return
	}
	usuario, ok := UsuarioDaRequisicao(r.Context())
	if !ok || usuario.Papel != model.PapelAdmin {
		http.Error(w, "Apenas administradores podem fechar o ano letivo.", http.StatusForbidden)
		return
	}
	instituicaoID, err := uuid.Parse(r.FormValue("instituicao_id"))
	if err != nil || instituicaoID == uuid.Nil {
		http.Error(w, "Identificador de instituição inválido.", http.StatusBadRequest)
		return
	}
	ano, err := strconv.Atoi(r.FormValue("ano_letivo"))
	if err != nil || ano < 2000 {
		http.Error(w, "Ano letivo inválido.", http.StatusBadRequest)
		return
	}
	if err := h.useCases.FecharAno(r.Context(), instituicaoID, ano, usuario); err != nil {
		slog.ErrorContext(r.Context(), "falha ao fechar ano letivo", "instituicao_id", instituicaoID, "ano_letivo", ano, "error", err)
		http.Error(w, "Não foi possível fechar o ano. Ative uma política completa primeiro.", http.StatusBadRequest)
		return
	}
	http.Redirect(w, r, "/politicas-avaliacao", http.StatusSeeOther)
}

func (h *politicaAvaliacaoHandler) novaRecuperacao(w http.ResponseWriter, r *http.Request) {
	usuario, ok := UsuarioDaRequisicao(r.Context())
	if !ok || usuario.Papel != model.PapelAdmin {
		http.Error(w, "Apenas administradores podem registrar recuperação.", http.StatusForbidden)
		return
	}
	page, err := h.carregarFormularioRecuperacao(r.Context(), uuid.Nil)
	if err != nil {
		slog.ErrorContext(r.Context(), "falha ao preparar formulário de recuperação", "error", err)
		http.Error(w, "Não foi possível carregar os dados para recuperação.", http.StatusInternalServerError)
		return
	}
	if raw := r.URL.Query().Get("turma_id"); raw != "" {
		turmaID, err := uuid.Parse(raw)
		if err != nil || turmaID == uuid.Nil {
			http.Error(w, "Identificador de turma inválido.", http.StatusBadRequest)
			return
		}
		page.Nota.TurmaID = turmaID
		page.Alunos, err = h.useCases.ListarAlunos(r.Context(), turmaID)
		if err != nil {
			slog.ErrorContext(r.Context(), "falha ao listar alunos da recuperação", "turma_id", turmaID, "error", err)
			http.Error(w, "Não foi possível carregar os alunos da turma.", http.StatusInternalServerError)
			return
		}
	}
	h.render(w, http.StatusOK, "recuperacao_form.html", page)
}

func (h *politicaAvaliacaoHandler) registrarRecuperacao(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulário inválido.", http.StatusBadRequest)
		return
	}
	usuario, ok := UsuarioDaRequisicao(r.Context())
	if !ok || usuario.Papel != model.PapelAdmin {
		http.Error(w, "Apenas administradores podem registrar recuperação.", http.StatusForbidden)
		return
	}
	page, err := h.carregarFormularioRecuperacao(r.Context(), uuid.Nil)
	if err != nil {
		slog.ErrorContext(r.Context(), "falha ao carregar dados para recuperação", "error", err)
		http.Error(w, "Não foi possível carregar os dados para recuperação.", http.StatusInternalServerError)
		return
	}
	page.Nota = model.NotaRecuperacao{
		Observacao: strings.TrimSpace(r.FormValue("observacao")),
	}
	page.Nota.TurmaID, err = uuid.Parse(r.FormValue("turma_id"))
	if err != nil || page.Nota.TurmaID == uuid.Nil {
		page.Erro = "Selecione uma turma válida."
	} else {
		page.Alunos, err = h.useCases.ListarAlunos(r.Context(), page.Nota.TurmaID)
		if err != nil {
			slog.ErrorContext(r.Context(), "falha ao listar alunos da recuperação", "error", err)
			http.Error(w, "Não foi possível carregar os alunos da turma.", http.StatusInternalServerError)
			return
		}
	}
	if page.Erro == "" {
		page.Nota.AlunoID, err = uuid.Parse(r.FormValue("aluno_id"))
		if err != nil || page.Nota.AlunoID == uuid.Nil {
			page.Erro = "Selecione um aluno válido."
		}
	}
	if page.Erro == "" {
		page.Nota.DisciplinaID, err = uuid.Parse(r.FormValue("disciplina_id"))
		if err != nil || page.Nota.DisciplinaID == uuid.Nil {
			page.Erro = "Selecione uma disciplina válida."
		}
	}
	if page.Erro == "" {
		if raw := r.FormValue("periodo_letivo_id"); raw != "" {
			periodoID, parseErr := uuid.Parse(raw)
			if parseErr != nil || periodoID == uuid.Nil {
				page.Erro = "Selecione um período válido."
			} else {
				page.Nota.PeriodoLetivoID = &periodoID
			}
		}
	}
	if page.Erro == "" {
		page.Nota.Valor, err = parseNota(r.FormValue("valor"))
		if err != nil {
			page.Erro = err.Error()
		}
	}
	if page.Erro != "" {
		h.render(w, http.StatusBadRequest, "recuperacao_form.html", page)
		return
	}
	if err := h.useCases.RegistrarRecuperacao(r.Context(), page.Nota, usuario); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "Turma ou aluno não encontrado.", http.StatusNotFound)
			return
		}
		slog.ErrorContext(r.Context(), "falha ao registrar nota de recuperação", "turma_id", page.Nota.TurmaID, "error", err)
		page.Erro = "Não foi possível registrar a recuperação. Verifique a política ativa, o período e a matrícula."
		h.render(w, http.StatusBadRequest, "recuperacao_form.html", page)
		return
	}
	http.Redirect(w, r, "/boletins/turmas/"+page.Nota.TurmaID.String(), http.StatusSeeOther)
}

func (h *politicaAvaliacaoHandler) carregarFormularioPolitica(ctx context.Context) (politicaFormPage, error) {
	instituicoes, err := h.useCases.ListarInstituicoes(ctx)
	if err != nil {
		return politicaFormPage{}, err
	}
	return politicaFormPage{Instituicoes: instituicoes}, nil
}

func (h *politicaAvaliacaoHandler) carregarFormularioRecuperacao(
	ctx context.Context,
	turmaID uuid.UUID,
) (recuperacaoFormPage, error) {
	turmas, err := h.useCases.ListarTurmas(ctx)
	if err != nil {
		return recuperacaoFormPage{}, err
	}
	disciplinas, err := h.useCases.ListarDisciplinas(ctx)
	if err != nil {
		return recuperacaoFormPage{}, err
	}
	periodos, err := h.useCases.ListarPeriodos(ctx)
	if err != nil {
		return recuperacaoFormPage{}, err
	}
	page := recuperacaoFormPage{Turmas: turmas, Disciplinas: disciplinas, Periodos: periodos}
	if turmaID != uuid.Nil {
		page.Nota.TurmaID = turmaID
		page.Alunos, err = h.useCases.ListarAlunos(ctx, turmaID)
	}
	return page, err
}

func politicaDoFormulario(r *http.Request) (model.PoliticaAvaliacao, error) {
	politica := model.PoliticaAvaliacao{
		AnoLetivo:         0,
		EscopoRecuperacao: model.EscopoRecuperacao(r.FormValue("escopo_recuperacao")),
		MetodoMediaAnual:  model.MetodoMediaAnual(r.FormValue("metodo_media_anual")),
		FormulaRecuperacao: model.FormulaRecuperacao(
			r.FormValue("formula_recuperacao"),
		),
		Status: model.StatusPoliticaRascunho,
	}
	var err error
	politica.InstituicaoID, err = uuid.Parse(r.FormValue("instituicao_id"))
	if err != nil || politica.InstituicaoID == uuid.Nil {
		return politica, errors.New("selecione uma instituição válida")
	}
	politica.AnoLetivo, err = strconv.Atoi(r.FormValue("ano_letivo"))
	if err != nil {
		return politica, errors.New("informe um ano letivo válido")
	}
	if politica.MediaAprovacao, err = parseNotaOpcional(r.FormValue("media_aprovacao")); err != nil {
		return politica, fmt.Errorf("média de aprovação: %w", err)
	}
	if politica.FrequenciaMinima, err = parsePercentualOpcional(r.FormValue("frequencia_minima")); err != nil {
		return politica, fmt.Errorf("frequência mínima: %w", err)
	}
	if politica.MediaMinimaRecuperacao, err = parseNotaOpcional(r.FormValue("media_minima_recuperacao")); err != nil {
		return politica, fmt.Errorf("média mínima para recuperação: %w", err)
	}
	if err := domain.ValidarPoliticaAvaliacao(politica); err != nil {
		return politica, err
	}
	return politica, nil
}

func parseNotaOpcional(raw string) (*int, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	value, err := parseNota(raw)
	if err != nil {
		return nil, err
	}
	return &value, nil
}

func parsePercentualOpcional(raw string) (*int, error) {
	raw = strings.TrimSpace(strings.ReplaceAll(raw, ",", "."))
	if raw == "" {
		return nil, nil
	}
	if strings.Contains(raw, "-") || strings.Contains(raw, "+") {
		return nil, errors.New("informe um percentual entre 0,00 e 100,00")
	}
	partes := strings.Split(raw, ".")
	if len(partes) > 2 || partes[0] == "" {
		return nil, errors.New("informe um percentual entre 0,00 e 100,00")
	}
	for _, parte := range partes {
		for _, digito := range parte {
			if digito < '0' || digito > '9' {
				return nil, errors.New("informe um percentual entre 0,00 e 100,00")
			}
		}
	}
	inteiro, err := strconv.Atoi(partes[0])
	if err != nil || inteiro > 100 {
		return nil, errors.New("informe um percentual entre 0,00 e 100,00")
	}
	decimal := 0
	if len(partes) == 2 {
		if len(partes[1]) == 0 || len(partes[1]) > 2 {
			return nil, errors.New("o percentual aceita no máximo duas casas decimais")
		}
		if len(partes[1]) == 1 {
			partes[1] += "0"
		}
		decimal, err = strconv.Atoi(partes[1])
		if err != nil || (inteiro == 100 && decimal != 0) {
			return nil, errors.New("informe um percentual entre 0,00 e 100,00")
		}
	}
	value := inteiro*100 + decimal
	return &value, nil
}

func (h *politicaAvaliacaoHandler) render(w http.ResponseWriter, status int, nome string, dados any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := h.templates.ExecuteTemplate(w, nome, dados); err != nil {
		slog.Error("falha ao renderizar política de avaliação", "template", nome, "error", err)
	}
}
