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
)

const cookieSessao = "gestao_sessao"

type AuthUseCases interface {
	AutenticarUsuario(context.Context, string, string) (model.Usuario, error)
	CriarSessao(context.Context, uuid.UUID) (string, time.Time, error)
	ResolverSessao(context.Context, string) (model.Usuario, error)
	RevogarSessao(context.Context, string) error
	ListarUsuarios(context.Context) ([]model.Usuario, error)
	ListarTurmas(context.Context) ([]model.Turma, error)
	CriarProfessor(context.Context, *model.Usuario, string, []uuid.UUID) error
}

type AuthService struct{}

func (AuthService) AutenticarUsuario(ctx context.Context, email, senha string) (model.Usuario, error) {
	return service.AutenticarUsuario(ctx, email, senha)
}

func (AuthService) CriarSessao(ctx context.Context, usuarioID uuid.UUID) (string, time.Time, error) {
	return service.CriarSessao(ctx, usuarioID)
}

func (AuthService) ResolverSessao(ctx context.Context, token string) (model.Usuario, error) {
	return service.ResolverSessao(ctx, token)
}

func (AuthService) RevogarSessao(ctx context.Context, token string) error {
	return service.RevogarSessao(ctx, token)
}

func (AuthService) ListarUsuarios(ctx context.Context) ([]model.Usuario, error) {
	return service.ListarUsuarios(ctx)
}

func (AuthService) ListarTurmas(ctx context.Context) ([]model.Turma, error) {
	return service.ListarTodasTurmasAcademicas(ctx)
}

func (AuthService) CriarProfessor(ctx context.Context, usuario *model.Usuario, senha string, turmaIDs []uuid.UUID) error {
	return plataforma.Executar(ctx, service.CriarProfessor(usuario, senha, turmaIDs))
}

type autenticacaoHandler struct {
	useCases     AuthUseCases
	templates    *template.Template
	cookieSecure bool
}

type loginPage struct {
	Email string
	Erro  string
}

type usuariosPage struct {
	Usuarios []model.Usuario
}

type usuarioFormPage struct {
	Turmas []model.Turma
	Nome   string
	Email  string
	Erro   string
}

type usuarioContextKey struct{}

func NewAutenticacaoHandler(useCases AuthUseCases, cookieSecure bool) (*autenticacaoHandler, error) {
	if useCases == nil {
		return nil, errors.New("serviços de autenticação são obrigatórios")
	}
	templates, err := template.ParseFS(
		templateFiles,
		"templates/navigation.html",
		"templates/login.html",
		"templates/usuarios.html",
		"templates/usuario_form.html",
	)
	if err != nil {
		return nil, fmt.Errorf("falha ao carregar templates de autenticação: %w", err)
	}
	return &autenticacaoHandler{useCases: useCases, templates: templates, cookieSecure: cookieSecure}, nil
}

func (h *autenticacaoHandler) Handler(protected http.Handler) http.Handler {
	protectedMux := http.NewServeMux()
	protectedMux.HandleFunc("/logout", h.logout)
	protectedMux.HandleFunc("/usuarios", h.usuarios)
	protectedMux.HandleFunc("/usuarios/novo", h.novoUsuario)
	protectedMux.Handle("/", protected)

	mux := http.NewServeMux()
	mux.Handle("/login", h.comCabecalhos(http.NewCrossOriginProtection().Handler(http.HandlerFunc(h.login))))
	mux.Handle("GET /healthz", h.comCabecalhos(http.HandlerFunc(healthz)))
	mux.Handle("/", h.comCabecalhos(http.NewCrossOriginProtection().Handler(h.exigirAutenticacao(protectedMux))))
	return mux
}

func healthz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	db, err := plataforma.GetDB(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "health check falhou ao obter banco de dados", "error", err)
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
		return
	}
	if err := db.PingContext(ctx); err != nil {
		slog.ErrorContext(ctx, "health check falhou ao consultar banco de dados", "error", err)
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	if _, err := fmt.Fprintln(w, "ok"); err != nil {
		slog.ErrorContext(ctx, "health check falhou ao responder", "error", err)
	}
}

func (h *autenticacaoHandler) comCabecalhos(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; form-action 'self'; frame-ancestors 'none'; base-uri 'self'; object-src 'none'")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		if h.cookieSecure {
			w.Header().Set("Strict-Transport-Security", "max-age=31536000")
		}
		next.ServeHTTP(w, r)
	})
}

func (h *autenticacaoHandler) exigirAutenticacao(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(cookieSessao)
		if err != nil {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		usuario, err := h.useCases.ResolverSessao(r.Context(), cookie.Value)
		if errors.Is(err, sql.ErrNoRows) {
			h.limparCookie(w)
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		if err != nil {
			slog.ErrorContext(r.Context(), "falha ao validar sessão", "error", err)
			http.Error(w, "Não foi possível validar a sessão.", http.StatusInternalServerError)
			return
		}
		if usuario.Papel != model.PapelAdmin && usuario.Papel != model.PapelProfessor {
			http.Error(w, "Perfil de usuário inválido.", http.StatusForbidden)
			return
		}
		if usuario.Papel == model.PapelProfessor && !rotaPermitidaProfessor(r.URL.Path) {
			http.Error(w, "Seu perfil não tem acesso a esta área.", http.StatusForbidden)
			return
		}
		ctx := context.WithValue(r.Context(), usuarioContextKey{}, usuario)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func rotaPermitidaProfessor(path string) bool {
	return path == "/avaliacoes" || strings.HasPrefix(path, "/avaliacoes/") ||
		path == "/frequencia" || strings.HasPrefix(path, "/frequencia/") ||
		path == "/boletins" || strings.HasPrefix(path, "/boletins/") ||
		path == "/logout"
}

func UsuarioDaRequisicao(ctx context.Context) (model.Usuario, bool) {
	usuario, ok := ctx.Value(usuarioContextKey{}).(model.Usuario)
	return usuario, ok
}

func (h *autenticacaoHandler) login(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		if cookie, err := r.Cookie(cookieSessao); err == nil {
			_, err := h.useCases.ResolverSessao(r.Context(), cookie.Value)
			if err == nil {
				http.Redirect(w, r, "/", http.StatusSeeOther)
				return
			}
			if !errors.Is(err, sql.ErrNoRows) {
				slog.ErrorContext(r.Context(), "falha ao validar sessão na página de login", "error", err)
				http.Error(w, "Não foi possível validar a sessão.", http.StatusInternalServerError)
				return
			}
		}
		h.render(w, http.StatusOK, "login.html", loginPage{})
	case http.MethodPost:
		r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
		if err := r.ParseForm(); err != nil {
			http.Error(w, "Formulário inválido.", http.StatusBadRequest)
			return
		}
		usuario, err := h.useCases.AutenticarUsuario(r.Context(), r.FormValue("email"), r.FormValue("senha"))
		if errors.Is(err, service.ErrCredenciaisInvalidas) {
			h.render(w, http.StatusUnauthorized, "login.html", loginPage{
				Email: r.FormValue("email"),
				Erro:  "E-mail ou senha inválidos.",
			})
			return
		}
		if err != nil {
			slog.ErrorContext(r.Context(), "falha ao autenticar usuário", "error", err)
			http.Error(w, "Não foi possível iniciar a sessão.", http.StatusInternalServerError)
			return
		}
		token, expiraEm, err := h.useCases.CriarSessao(r.Context(), usuario.ID)
		if err != nil {
			slog.ErrorContext(r.Context(), "falha ao criar sessão do usuário", "usuario_id", usuario.ID, "error", err)
			http.Error(w, "Não foi possível iniciar a sessão.", http.StatusInternalServerError)
			return
		}
		http.SetCookie(w, &http.Cookie{
			Name:     cookieSessao,
			Value:    token,
			Path:     "/",
			Expires:  expiraEm,
			MaxAge:   int(time.Until(expiraEm).Seconds()),
			HttpOnly: true,
			Secure:   h.cookieSecure,
			SameSite: http.SameSiteStrictMode,
		})
		http.Redirect(w, r, "/", http.StatusSeeOther)
	default:
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, "Método não permitido.", http.StatusMethodNotAllowed)
	}
}

func (h *autenticacaoHandler) logout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "Método não permitido.", http.StatusMethodNotAllowed)
		return
	}
	if cookie, err := r.Cookie(cookieSessao); err == nil {
		if err := h.useCases.RevogarSessao(r.Context(), cookie.Value); err != nil {
			slog.ErrorContext(r.Context(), "falha ao encerrar sessão", "error", err)
			http.Error(w, "Não foi possível encerrar a sessão.", http.StatusInternalServerError)
			return
		}
	}
	h.limparCookie(w)
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func (h *autenticacaoHandler) limparCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     cookieSessao,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   h.cookieSecure,
		SameSite: http.SameSiteStrictMode,
	})
}

func (h *autenticacaoHandler) usuarios(w http.ResponseWriter, r *http.Request) {
	usuario, _ := UsuarioDaRequisicao(r.Context())
	if usuario.Papel != model.PapelAdmin {
		http.Error(w, "Apenas administradores podem gerenciar usuários.", http.StatusForbidden)
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "Método não permitido.", http.StatusMethodNotAllowed)
		return
	}
	usuarios, err := h.useCases.ListarUsuarios(r.Context())
	if err != nil {
		slog.ErrorContext(r.Context(), "falha ao listar usuários", "error", err)
		http.Error(w, "Não foi possível carregar os usuários.", http.StatusInternalServerError)
		return
	}
	h.render(w, http.StatusOK, "usuarios.html", usuariosPage{Usuarios: usuarios})
}

func (h *autenticacaoHandler) novoUsuario(w http.ResponseWriter, r *http.Request) {
	usuarioAtual, _ := UsuarioDaRequisicao(r.Context())
	if usuarioAtual.Papel != model.PapelAdmin {
		http.Error(w, "Apenas administradores podem gerenciar usuários.", http.StatusForbidden)
		return
	}
	turmas, err := h.useCases.ListarTurmas(r.Context())
	if err != nil {
		slog.ErrorContext(r.Context(), "falha ao listar turmas para usuário", "error", err)
		http.Error(w, "Não foi possível carregar as turmas.", http.StatusInternalServerError)
		return
	}
	page := usuarioFormPage{Turmas: turmas}
	if r.Method == http.MethodGet {
		h.render(w, http.StatusOK, "usuario_form.html", page)
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, "Método não permitido.", http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulário inválido.", http.StatusBadRequest)
		return
	}
	page.Nome = strings.TrimSpace(r.FormValue("nome"))
	page.Email = strings.ToLower(strings.TrimSpace(r.FormValue("email")))
	usuario := model.Usuario{Nome: page.Nome, Email: page.Email, Papel: model.PapelProfessor}
	if err := domain.ValidarUsuario(usuario, r.FormValue("senha")); err != nil {
		page.Erro = err.Error()
		h.render(w, http.StatusBadRequest, "usuario_form.html", page)
		return
	}
	turmaIDs := make([]uuid.UUID, 0, len(r.Form["turma_id"]))
	for _, rawID := range r.Form["turma_id"] {
		id, err := uuid.Parse(rawID)
		if err != nil || id == uuid.Nil {
			page.Erro = "Uma das turmas selecionadas é inválida."
			h.render(w, http.StatusBadRequest, "usuario_form.html", page)
			return
		}
		turmaIDs = append(turmaIDs, id)
	}
	if len(turmaIDs) == 0 {
		page.Erro = "Atribua ao menos uma turma ao professor."
		h.render(w, http.StatusBadRequest, "usuario_form.html", page)
		return
	}
	if err := validarTurmasUnicas(turmaIDs); err != nil {
		page.Erro = err.Error()
		h.render(w, http.StatusBadRequest, "usuario_form.html", page)
		return
	}
	if err := h.useCases.CriarProfessor(r.Context(), &usuario, r.FormValue("senha"), turmaIDs); err != nil {
		slog.ErrorContext(r.Context(), "falha ao criar professor", "error", err)
		http.Error(w, "Não foi possível criar o professor. Verifique se o e-mail já está cadastrado.", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/usuarios", http.StatusSeeOther)
}

func validarTurmasUnicas(turmaIDs []uuid.UUID) error {
	seen := make(map[uuid.UUID]struct{}, len(turmaIDs))
	for _, id := range turmaIDs {
		if _, ok := seen[id]; ok {
			return errors.New("a mesma turma não pode ser atribuída mais de uma vez")
		}
		seen[id] = struct{}{}
	}
	return nil
}

func (h *autenticacaoHandler) render(w http.ResponseWriter, status int, nome string, dados any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := h.templates.ExecuteTemplate(w, nome, dados); err != nil {
		slog.Error("falha ao renderizar página de autenticação", "template", nome, "error", err)
	}
}
