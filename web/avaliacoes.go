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

type AvaliacaoUseCases interface {
	ListarAvaliacoes(context.Context, model.Usuario) ([]model.Avaliacao, error)
	ListarPeriodosLetivos(context.Context) ([]model.PeriodoLetivo, error)
	ListarTurmas(context.Context, model.Usuario) ([]model.Turma, error)
	ListarDisciplinas(context.Context, model.Usuario) ([]model.Disciplina, error)
	BuscarAvaliacao(context.Context, model.Usuario, uuid.UUID) (model.Avaliacao, error)
	ListarAlunos(context.Context, model.Usuario, uuid.UUID) ([]model.AlunoAvaliacao, error)
	CriarAvaliacao(context.Context, *model.Avaliacao, model.Usuario) error
	RegistrarNotas(context.Context, uuid.UUID, model.Usuario, []model.AlunoAvaliacao) error
	CriarPeriodo(context.Context, *model.PeriodoLetivo) error
}

type AvaliacaoService struct{}

func (AvaliacaoService) ListarAvaliacoes(ctx context.Context, usuario model.Usuario) ([]model.Avaliacao, error) {
	return service.ListarAvaliacoes(ctx, usuario)
}

func (AvaliacaoService) ListarPeriodosLetivos(ctx context.Context) ([]model.PeriodoLetivo, error) {
	return service.ListarPeriodosLetivos(ctx)
}

func (AvaliacaoService) ListarTurmas(ctx context.Context, usuario model.Usuario) ([]model.Turma, error) {
	return service.ListarTurmasAvaliacao(ctx, usuario)
}

func (AvaliacaoService) ListarDisciplinas(ctx context.Context, usuario model.Usuario) ([]model.Disciplina, error) {
	return service.ListarDisciplinasAvaliacao(ctx, usuario)
}

func (AvaliacaoService) BuscarAvaliacao(ctx context.Context, usuario model.Usuario, id uuid.UUID) (model.Avaliacao, error) {
	return service.BuscarAvaliacao(ctx, usuario, id)
}

func (AvaliacaoService) ListarAlunos(ctx context.Context, usuario model.Usuario, id uuid.UUID) ([]model.AlunoAvaliacao, error) {
	return service.ListarAlunosAvaliacao(ctx, usuario, id)
}

func (AvaliacaoService) CriarAvaliacao(ctx context.Context, avaliacao *model.Avaliacao, usuario model.Usuario) error {
	return plataforma.Executar(ctx, service.CriarAvaliacao(avaliacao, usuario))
}

func (AvaliacaoService) RegistrarNotas(ctx context.Context, id uuid.UUID, usuario model.Usuario, alunos []model.AlunoAvaliacao) error {
	return plataforma.Executar(ctx, service.RegistrarNotasAvaliacao(id, usuario, alunos))
}

func (AvaliacaoService) CriarPeriodo(ctx context.Context, periodo *model.PeriodoLetivo) error {
	return plataforma.Executar(ctx, service.CriarPeriodoLetivo(periodo))
}

type avaliacoesHandler struct {
	useCases  AvaliacaoUseCases
	templates *template.Template
}

type avaliacaoListPage struct {
	Avaliacoes []model.Avaliacao
}

type avaliacaoFormPage struct {
	Turmas      []model.Turma
	Disciplinas []model.Disciplina
	Periodos    []model.PeriodoLetivo
	Values      model.Avaliacao
	Erro        string
}

type avaliacaoDetailPage struct {
	Avaliacao model.Avaliacao
	Alunos    []model.AlunoAvaliacao
	Erro      string
	Sucesso   string
}

type periodoFormPage struct {
	Periodo model.PeriodoLetivo
	Erro    string
}

func NewAvaliacoesHandler(useCases AvaliacaoUseCases) (http.Handler, error) {
	if useCases == nil {
		return nil, errors.New("serviços de avaliação são obrigatórios")
	}
	templates, err := template.New("avaliacoes").Funcs(template.FuncMap{
		"notaTexto": func(valor *int) string {
			if valor == nil {
				return ""
			}
			return formatarNotaTexto(*valor)
		},
		"notaDecimal": func(valor int) string {
			return formatarNotaTexto(valor)
		},
		"notaInput": func(valor int) string {
			return fmt.Sprintf("%d.%02d", valor/100, valor%100)
		},
		"notaInputOpcional": func(valor *int) string {
			if valor == nil {
				return ""
			}
			return fmt.Sprintf("%d.%02d", *valor/100, *valor%100)
		},
	}).ParseFS(
		templateFiles,
		"templates/navigation.html",
		"templates/avaliacoes.html",
		"templates/avaliacao_form.html",
		"templates/avaliacao_detalhe.html",
		"templates/periodo_form.html",
	)
	if err != nil {
		return nil, fmt.Errorf("falha ao carregar templates de avaliação: %w", err)
	}
	handler := &avaliacoesHandler{useCases: useCases, templates: templates}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /avaliacoes", handler.listar)
	mux.HandleFunc("GET /avaliacoes/nova", handler.nova)
	mux.HandleFunc("POST /avaliacoes", handler.criar)
	mux.HandleFunc("GET /avaliacoes/{id}", handler.detalhar)
	mux.HandleFunc("POST /avaliacoes/{id}/notas", handler.registrarNotas)
	mux.HandleFunc("GET /periodos/novo", handler.novoPeriodo)
	mux.HandleFunc("POST /periodos", handler.criarPeriodo)
	return http.NewCrossOriginProtection().Handler(mux), nil
}

func (h *avaliacoesHandler) listar(w http.ResponseWriter, r *http.Request) {
	usuario, ok := UsuarioDaRequisicao(r.Context())
	if !ok {
		http.Error(w, "Sessão inválida.", http.StatusUnauthorized)
		return
	}
	avaliacoes, err := h.useCases.ListarAvaliacoes(r.Context(), usuario)
	if err != nil {
		slog.ErrorContext(r.Context(), "falha ao listar avaliações", "error", err)
		http.Error(w, "Não foi possível carregar as avaliações.", http.StatusInternalServerError)
		return
	}
	h.render(w, http.StatusOK, "avaliacoes.html", avaliacaoListPage{Avaliacoes: avaliacoes})
}

func (h *avaliacoesHandler) nova(w http.ResponseWriter, r *http.Request) {
	usuario, ok := UsuarioDaRequisicao(r.Context())
	if !ok {
		http.Error(w, "Sessão inválida.", http.StatusUnauthorized)
		return
	}
	page, err := h.carregarFormAvaliacao(r, usuario)
	if err != nil {
		slog.ErrorContext(r.Context(), "falha ao preparar formulário de avaliação", "error", err)
		http.Error(w, "Não foi possível carregar os dados para a avaliação.", http.StatusInternalServerError)
		return
	}
	h.render(w, http.StatusOK, "avaliacao_form.html", page)
}

func (h *avaliacoesHandler) carregarFormAvaliacao(r *http.Request, usuario model.Usuario) (avaliacaoFormPage, error) {
	turmas, err := h.useCases.ListarTurmas(r.Context(), usuario)
	if err != nil {
		return avaliacaoFormPage{}, err
	}
	disciplinas, err := h.useCases.ListarDisciplinas(r.Context(), usuario)
	if err != nil {
		return avaliacaoFormPage{}, err
	}
	periodos, err := h.useCases.ListarPeriodosLetivos(r.Context())
	if err != nil {
		return avaliacaoFormPage{}, err
	}
	return avaliacaoFormPage{Turmas: turmas, Disciplinas: disciplinas, Periodos: periodos}, nil
}

func (h *avaliacoesHandler) criar(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulário inválido.", http.StatusBadRequest)
		return
	}
	usuario, ok := UsuarioDaRequisicao(r.Context())
	if !ok {
		http.Error(w, "Sessão inválida.", http.StatusUnauthorized)
		return
	}
	page, err := h.carregarFormAvaliacao(r, usuario)
	if err != nil {
		slog.ErrorContext(r.Context(), "falha ao carregar dados da avaliação", "error", err)
		http.Error(w, "Não foi possível carregar os dados da avaliação.", http.StatusInternalServerError)
		return
	}
	page.Values.Titulo = strings.TrimSpace(r.FormValue("titulo"))
	page.Values.Descricao = strings.TrimSpace(r.FormValue("descricao"))
	page.Values.Tipo = model.TipoAvaliacao(r.FormValue("tipo"))
	page.Values.Peso, err = strconv.Atoi(r.FormValue("peso"))
	if err != nil {
		page.Erro = "Informe um peso inteiro válido."
		h.render(w, http.StatusBadRequest, "avaliacao_form.html", page)
		return
	}
	page.Values.NotaMaxima, err = parseNota(r.FormValue("nota_maxima"))
	if err != nil {
		page.Erro = err.Error()
		h.render(w, http.StatusBadRequest, "avaliacao_form.html", page)
		return
	}
	page.Values.TurmaID, err = uuid.Parse(r.FormValue("turma_id"))
	if err != nil {
		page.Erro = "Selecione uma turma válida."
		h.render(w, http.StatusBadRequest, "avaliacao_form.html", page)
		return
	}
	page.Values.DisciplinaID, err = uuid.Parse(r.FormValue("disciplina_id"))
	if err != nil {
		page.Erro = "Selecione uma disciplina válida."
		h.render(w, http.StatusBadRequest, "avaliacao_form.html", page)
		return
	}
	page.Values.PeriodoLetivoID, err = uuid.Parse(r.FormValue("periodo_letivo_id"))
	if err != nil {
		page.Erro = "Selecione um período letivo válido."
		h.render(w, http.StatusBadRequest, "avaliacao_form.html", page)
		return
	}
	data, err := time.Parse("2006-01-02", r.FormValue("data_aplicacao"))
	if err != nil {
		page.Erro = "Informe uma data de aplicação válida."
		h.render(w, http.StatusBadRequest, "avaliacao_form.html", page)
		return
	}
	page.Values.DataAplicacao = time.Date(data.Year(), data.Month(), data.Day(), 12, 0, 0, 0, time.UTC)
	if err := domain.ValidarAvaliacao(page.Values); err != nil {
		page.Erro = err.Error()
		h.render(w, http.StatusBadRequest, "avaliacao_form.html", page)
		return
	}
	if err := h.useCases.CriarAvaliacao(r.Context(), &page.Values, usuario); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "Você não tem acesso à turma selecionada.", http.StatusForbidden)
			return
		}
		slog.ErrorContext(r.Context(), "falha ao criar avaliação", "error", err)
		http.Error(w, "Não foi possível criar a avaliação. Verifique a turma, disciplina e período letivo.", http.StatusBadRequest)
		return
	}
	http.Redirect(w, r, "/avaliacoes/"+page.Values.ID.String(), http.StatusSeeOther)
}

func (h *avaliacoesHandler) detalhar(w http.ResponseWriter, r *http.Request) {
	usuario, ok := UsuarioDaRequisicao(r.Context())
	if !ok {
		http.Error(w, "Sessão inválida.", http.StatusUnauthorized)
		return
	}
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil || id == uuid.Nil {
		http.Error(w, "Identificador de avaliação inválido.", http.StatusBadRequest)
		return
	}
	avaliacao, err := h.useCases.BuscarAvaliacao(r.Context(), usuario, id)
	if errors.Is(err, sql.ErrNoRows) {
		http.Error(w, "Avaliação não encontrada.", http.StatusNotFound)
		return
	}
	if err != nil {
		slog.ErrorContext(r.Context(), "falha ao buscar avaliação", "avaliacao_id", id, "error", err)
		http.Error(w, "Não foi possível carregar a avaliação.", http.StatusInternalServerError)
		return
	}
	alunos, err := h.useCases.ListarAlunos(r.Context(), usuario, id)
	if err != nil {
		slog.ErrorContext(r.Context(), "falha ao listar alunos da avaliação", "avaliacao_id", id, "error", err)
		http.Error(w, "Não foi possível carregar os alunos da avaliação.", http.StatusInternalServerError)
		return
	}
	h.render(w, http.StatusOK, "avaliacao_detalhe.html", avaliacaoDetailPage{
		Avaliacao: avaliacao,
		Alunos:    alunos,
	})
}

func (h *avaliacoesHandler) registrarNotas(w http.ResponseWriter, r *http.Request) {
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
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil || id == uuid.Nil {
		http.Error(w, "Identificador de avaliação inválido.", http.StatusBadRequest)
		return
	}
	alunos, err := h.useCases.ListarAlunos(r.Context(), usuario, id)
	if errors.Is(err, sql.ErrNoRows) {
		http.Error(w, "Avaliação não encontrada.", http.StatusNotFound)
		return
	}
	if err != nil {
		slog.ErrorContext(r.Context(), "falha ao validar alunos para lançamento", "avaliacao_id", id, "error", err)
		http.Error(w, "Não foi possível carregar os alunos da avaliação.", http.StatusInternalServerError)
		return
	}
	notas := make([]model.AlunoAvaliacao, 0, len(alunos))
	for _, aluno := range alunos {
		raw := strings.TrimSpace(r.FormValue("nota_" + aluno.AlunoID.String()))
		if raw == "" {
			continue
		}
		valor, err := parseNota(raw)
		if err != nil {
			http.Error(w, fmt.Sprintf("Nota inválida para %s: %s", aluno.AlunoNome, err), http.StatusBadRequest)
			return
		}
		notas = append(notas, model.AlunoAvaliacao{
			AlunoID:    aluno.AlunoID,
			Valor:      &valor,
			Observacao: strings.TrimSpace(r.FormValue("observacao_" + aluno.AlunoID.String())),
		})
	}
	if len(notas) == 0 {
		http.Error(w, "Informe ao menos uma nota para registrar.", http.StatusBadRequest)
		return
	}
	if err := h.useCases.RegistrarNotas(r.Context(), id, usuario, notas); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "Avaliação não encontrada ou sem acesso à turma.", http.StatusNotFound)
			return
		}
		slog.ErrorContext(r.Context(), "falha ao registrar notas", "avaliacao_id", id, "error", err)
		http.Error(w, "Não foi possível registrar as notas. Verifique os valores e matrículas.", http.StatusBadRequest)
		return
	}
	http.Redirect(w, r, "/avaliacoes/"+id.String(), http.StatusSeeOther)
}

func (h *avaliacoesHandler) novoPeriodo(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "Método não permitido.", http.StatusMethodNotAllowed)
		return
	}
	h.render(w, http.StatusOK, "periodo_form.html", periodoFormPage{})
}

func (h *avaliacoesHandler) criarPeriodo(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulário inválido.", http.StatusBadRequest)
		return
	}
	periodo := model.PeriodoLetivo{Nome: strings.TrimSpace(r.FormValue("nome"))}
	anoLetivo, err := strconv.Atoi(r.FormValue("ano_letivo"))
	if err != nil {
		anoLetivo = 0
	}
	ordem, err := strconv.Atoi(r.FormValue("ordem"))
	if err != nil {
		ordem = 0
	}
	periodo.AnoLetivo = anoLetivo
	periodo.Ordem = ordem
	dataInicio, err := time.Parse("2006-01-02", r.FormValue("data_inicio"))
	periodo.DataInicio = dataInicio
	if err == nil {
		periodo.DataFim, err = time.Parse("2006-01-02", r.FormValue("data_fim"))
	}
	if err != nil {
		h.render(w, http.StatusBadRequest, "periodo_form.html", periodoFormPage{
			Periodo: periodo,
			Erro:    "Informe datas de início e fim válidas.",
		})
		return
	}
	periodo.DataInicio = time.Date(periodo.DataInicio.Year(), periodo.DataInicio.Month(), periodo.DataInicio.Day(), 0, 0, 0, 0, time.UTC)
	periodo.DataFim = time.Date(periodo.DataFim.Year(), periodo.DataFim.Month(), periodo.DataFim.Day(), 23, 59, 59, 0, time.UTC)
	if err := domain.ValidarPeriodoLetivo(periodo); err != nil {
		h.render(w, http.StatusBadRequest, "periodo_form.html", periodoFormPage{Periodo: periodo, Erro: err.Error()})
		return
	}
	if err := h.useCases.CriarPeriodo(r.Context(), &periodo); err != nil {
		slog.ErrorContext(r.Context(), "falha ao criar período letivo", "error", err)
		http.Error(w, "Não foi possível criar o período. Verifique se a ordem já existe neste ano.", http.StatusConflict)
		return
	}
	http.Redirect(w, r, "/avaliacoes/nova", http.StatusSeeOther)
}

func parseNota(valor string) (int, error) {
	valor = strings.TrimSpace(valor)
	if valor == "" {
		return 0, errors.New("a nota é obrigatória")
	}
	if strings.Contains(valor, ",") && strings.Contains(valor, ".") {
		return 0, errors.New("use apenas vírgula ou ponto decimal")
	}
	valor = strings.ReplaceAll(valor, ",", ".")
	partes := strings.Split(valor, ".")
	if len(partes) > 2 || partes[0] == "" {
		return 0, errors.New("informe uma nota entre 0,00 e 10,00")
	}
	for _, parte := range partes {
		for _, digito := range parte {
			if digito < '0' || digito > '9' {
				return 0, errors.New("informe uma nota entre 0,00 e 10,00")
			}
		}
	}
	inteiro, err := strconv.Atoi(partes[0])
	if err != nil || inteiro < 0 || inteiro > 10 {
		return 0, errors.New("informe uma nota entre 0,00 e 10,00")
	}
	decimal := 0
	if len(partes) == 2 {
		if len(partes[1]) == 0 || len(partes[1]) > 2 {
			return 0, errors.New("a nota aceita no máximo duas casas decimais")
		}
		if len(partes[1]) == 1 {
			partes[1] += "0"
		}
		decimal, err = strconv.Atoi(partes[1])
		if err != nil || decimal < 0 || decimal > 99 {
			return 0, errors.New("informe centésimos válidos")
		}
	}
	resultado := inteiro*100 + decimal
	if resultado > domain.NotaMaximaEscala {
		return 0, errors.New("informe uma nota entre 0,00 e 10,00")
	}
	return resultado, nil
}

func formatarNotaTexto(valor int) string {
	return fmt.Sprintf("%d,%02d", valor/100, valor%100)
}

func (h *avaliacoesHandler) render(w http.ResponseWriter, status int, nome string, dados any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := h.templates.ExecuteTemplate(w, nome, dados); err != nil {
		slog.Error("falha ao renderizar página de avaliações", "template", nome, "error", err)
	}
}
