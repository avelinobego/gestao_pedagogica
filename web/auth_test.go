package web

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/avelinobego/gestao_pedagogica/model"
	"github.com/avelinobego/gestao_pedagogica/service"
	"github.com/google/uuid"
)

type fakeAuthUseCases struct {
	usuario           model.Usuario
	autenticarErr     error
	resolverErr       error
	criarSessaoErr    error
	revogarSessaoErr  error
	usuarios          []model.Usuario
	turmas            []model.Turma
	criarProfessorErr error
	revogada          bool
}

type fakeAvaliacaoUseCases struct {
	avaliacoes   []model.Avaliacao
	periodos     []model.PeriodoLetivo
	turmas       []model.Turma
	disciplinas  []model.Disciplina
	avaliacao    model.Avaliacao
	alunos       []model.AlunoAvaliacao
	created      *model.Avaliacao
	registradas  []model.AlunoAvaliacao
	createErr    error
	registrarErr error
}

type fakeFrequenciaUseCases struct {
	turmas      []model.Turma
	periodos    []model.PeriodoLetivo
	resumos     []model.ResumoChamada
	alunos      []model.AlunoChamada
	chamada     model.Frequencia
	registrados []model.AlunoChamada
	err         error
}

type fakeBoletimUseCases struct {
	turmas   []model.Turma
	boletins []model.BoletimAluno
}

func (f *fakeBoletimUseCases) ListarTurmas(context.Context, model.Usuario) ([]model.Turma, error) {
	return f.turmas, nil
}
func (f *fakeBoletimUseCases) ListarBoletins(context.Context, model.Usuario, uuid.UUID) ([]model.BoletimAluno, error) {
	return f.boletins, nil
}

func (f *fakeFrequenciaUseCases) ListarTurmas(context.Context, model.Usuario) ([]model.Turma, error) {
	return f.turmas, nil
}
func (f *fakeFrequenciaUseCases) ListarPeriodos(context.Context) ([]model.PeriodoLetivo, error) {
	return f.periodos, nil
}
func (f *fakeFrequenciaUseCases) ListarResumos(context.Context, model.Usuario) ([]model.ResumoChamada, error) {
	return f.resumos, nil
}
func (f *fakeFrequenciaUseCases) ListarAlunos(context.Context, model.Usuario, uuid.UUID, uuid.UUID, time.Time, int) ([]model.AlunoChamada, error) {
	return f.alunos, f.err
}
func (f *fakeFrequenciaUseCases) Registrar(_ context.Context, chamada model.Frequencia, _ model.Usuario, alunos []model.AlunoChamada) error {
	f.chamada = chamada
	f.registrados = alunos
	return f.err
}

func (f *fakeAvaliacaoUseCases) ListarAvaliacoes(context.Context, model.Usuario) ([]model.Avaliacao, error) {
	return f.avaliacoes, nil
}
func (f *fakeAvaliacaoUseCases) ListarPeriodosLetivos(context.Context) ([]model.PeriodoLetivo, error) {
	return f.periodos, nil
}
func (f *fakeAvaliacaoUseCases) ListarTurmas(context.Context, model.Usuario) ([]model.Turma, error) {
	return f.turmas, nil
}
func (f *fakeAvaliacaoUseCases) ListarDisciplinas(context.Context, model.Usuario) ([]model.Disciplina, error) {
	return f.disciplinas, nil
}
func (f *fakeAvaliacaoUseCases) BuscarAvaliacao(context.Context, model.Usuario, uuid.UUID) (model.Avaliacao, error) {
	return f.avaliacao, nil
}
func (f *fakeAvaliacaoUseCases) ListarAlunos(context.Context, model.Usuario, uuid.UUID) ([]model.AlunoAvaliacao, error) {
	return f.alunos, nil
}
func (f *fakeAvaliacaoUseCases) CriarAvaliacao(_ context.Context, avaliacao *model.Avaliacao, _ model.Usuario) error {
	f.created = avaliacao
	return f.createErr
}
func (f *fakeAvaliacaoUseCases) RegistrarNotas(_ context.Context, _ uuid.UUID, _ model.Usuario, notas []model.AlunoAvaliacao) error {
	f.registradas = notas
	return f.registrarErr
}
func (*fakeAvaliacaoUseCases) CriarPeriodo(context.Context, *model.PeriodoLetivo) error {
	return nil
}

func (f *fakeAuthUseCases) AutenticarUsuario(context.Context, string, string) (model.Usuario, error) {
	if f.autenticarErr != nil {
		return model.Usuario{}, f.autenticarErr
	}
	return f.usuario, nil
}

func (f *fakeAuthUseCases) CriarSessao(context.Context, uuid.UUID) (string, time.Time, error) {
	if f.criarSessaoErr != nil {
		return "", time.Time{}, f.criarSessaoErr
	}
	return "new-session", time.Now().Add(time.Hour), nil
}

func (f *fakeAuthUseCases) ResolverSessao(_ context.Context, token string) (model.Usuario, error) {
	if f.resolverErr != nil {
		return model.Usuario{}, f.resolverErr
	}
	if token != "admin-session" && token != "teacher-session" {
		return model.Usuario{}, sql.ErrNoRows
	}
	usuario := f.usuario
	if token == "admin-session" {
		usuario.Papel = model.PapelAdmin
	} else {
		usuario.Papel = model.PapelProfessor
	}
	usuario.ID = uuid.New()
	return usuario, nil
}

func (f *fakeAuthUseCases) RevogarSessao(context.Context, string) error {
	f.revogada = true
	return f.revogarSessaoErr
}

func (f *fakeAuthUseCases) ListarUsuarios(context.Context) ([]model.Usuario, error) {
	return f.usuarios, nil
}

func (f *fakeAuthUseCases) ListarTurmas(context.Context) ([]model.Turma, error) {
	return f.turmas, nil
}

func (f *fakeAuthUseCases) CriarProfessor(_ context.Context, _ *model.Usuario, _ string, _ []uuid.UUID) error {
	return f.criarProfessorErr
}

func TestNewHandlerExigeAutenticacao(t *testing.T) {
	handler, err := NewHandler(
		&fakeMatriculaUseCases{},
		&fakeAcademicoUseCases{},
		&fakeAvaliacaoUseCases{},
		&fakeFrequenciaUseCases{},
		&fakeBoletimUseCases{},
		&fakeAuthUseCases{},
		false,
	)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusSeeOther || res.Header().Get("Location") != "/login" {
		t.Fatalf("status = %d, Location = %q; esperava redirecionamento ao login", res.Code, res.Header().Get("Location"))
	}
}

func TestHealthCheckNaoExigeAutenticacao(t *testing.T) {
	handler, err := NewHandler(
		&fakeMatriculaUseCases{},
		&fakeAcademicoUseCases{},
		&fakeAvaliacaoUseCases{},
		&fakeFrequenciaUseCases{},
		&fakeBoletimUseCases{},
		&fakeAuthUseCases{},
		false,
	)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d; esperava indisponibilidade sem banco configurado", res.Code)
	}
	if res.Header().Get("Location") != "" {
		t.Fatal("health check não deveria redirecionar ao login")
	}
}

func TestProfessorNaoAcessaRotasAdministrativas(t *testing.T) {
	handler, err := NewHandler(
		&fakeMatriculaUseCases{},
		&fakeAcademicoUseCases{},
		&fakeAvaliacaoUseCases{},
		&fakeFrequenciaUseCases{},
		&fakeBoletimUseCases{},
		&fakeAuthUseCases{},
		false,
	)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/alunos", nil)
	req.AddCookie(&http.Cookie{Name: cookieSessao, Value: "teacher-session"})
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusForbidden {
		t.Fatalf("status = %d; esperado %d", res.Code, http.StatusForbidden)
	}
}

func TestLoginDefineCookieHttpOnlySeguro(t *testing.T) {
	auth := &fakeAuthUseCases{
		usuario: model.Usuario{ID: uuid.New(), Papel: model.PapelAdmin},
	}
	handler, err := NewHandler(
		&fakeMatriculaUseCases{},
		&fakeAcademicoUseCases{},
		&fakeAvaliacaoUseCases{},
		&fakeFrequenciaUseCases{},
		&fakeBoletimUseCases{},
		auth,
		true,
	)
	if err != nil {
		t.Fatal(err)
	}
	form := url.Values{"email": {"admin@example.com"}, "senha": {"senha-segura"}}
	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusSeeOther {
		t.Fatalf("status = %d; esperado %d, body: %s", res.Code, http.StatusSeeOther, res.Body.String())
	}
	cookies := res.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != cookieSessao {
		t.Fatalf("cookie de sessão ausente: %#v", cookies)
	}
	if !cookies[0].HttpOnly || !cookies[0].Secure || cookies[0].SameSite != http.SameSiteStrictMode {
		t.Errorf("atributos do cookie de sessão inseguros: %#v", cookies[0])
	}
}

func TestLoginFalhaGenericamenteParaCredenciaisInvalidas(t *testing.T) {
	auth := &fakeAuthUseCases{autenticarErr: service.ErrCredenciaisInvalidas}
	handler, err := NewHandler(
		&fakeMatriculaUseCases{},
		&fakeAcademicoUseCases{},
		&fakeAvaliacaoUseCases{},
		&fakeFrequenciaUseCases{},
		&fakeBoletimUseCases{},
		auth,
		false,
	)
	if err != nil {
		t.Fatal(err)
	}
	form := url.Values{"email": {"inexistente@example.com"}, "senha": {"incorreta"}}
	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusUnauthorized || !strings.Contains(res.Body.String(), "E-mail ou senha inválidos") {
		t.Fatalf("status = %d, body = %q", res.Code, res.Body.String())
	}
}

func TestLogoutRevogaSessao(t *testing.T) {
	auth := &fakeAuthUseCases{}
	handler, err := NewHandler(
		&fakeMatriculaUseCases{},
		&fakeAcademicoUseCases{},
		&fakeAvaliacaoUseCases{},
		&fakeFrequenciaUseCases{},
		&fakeBoletimUseCases{},
		auth,
		false,
	)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/logout", nil)
	req.AddCookie(&http.Cookie{Name: cookieSessao, Value: "admin-session"})
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusSeeOther || !auth.revogada {
		t.Fatalf("status = %d, sessão revogada = %v", res.Code, auth.revogada)
	}
}

func TestFalhaDeBancoAoResolverSessaoNaoViraRedirecionamento(t *testing.T) {
	auth := &fakeAuthUseCases{resolverErr: errors.New("db down")}
	handler, err := NewHandler(
		&fakeMatriculaUseCases{},
		&fakeAcademicoUseCases{},
		&fakeAvaliacaoUseCases{},
		&fakeFrequenciaUseCases{},
		&fakeBoletimUseCases{},
		auth,
		false,
	)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(&http.Cookie{Name: cookieSessao, Value: "admin-session"})
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d; esperado %d", res.Code, http.StatusInternalServerError)
	}
}
