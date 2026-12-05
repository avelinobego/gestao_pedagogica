package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/avelinobego/gestao_pedagogica/domain"
	"github.com/avelinobego/gestao_pedagogica/model"
	"github.com/avelinobego/gestao_pedagogica/shared/plataforma"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"golang.org/x/crypto/bcrypt"
)

var ErrCredenciaisInvalidas = errors.New("e-mail ou senha inválidos")

const duracaoSessao = 8 * time.Hour

type usuarioCredencial struct {
	model.Usuario
	SenhaHash string `db:"senha_hash"`
}

func CriarProfessor(usuario *model.Usuario, senha string, turmaIDs []uuid.UUID) plataforma.Handler {
	return func(tx *sqlx.Tx, ctx context.Context) error {
		if usuario == nil {
			return errors.New("usuário não pode ser nil")
		}
		usuario.Papel = model.PapelProfessor
		usuario.Email = strings.ToLower(strings.TrimSpace(usuario.Email))
		if err := domain.ValidarUsuario(*usuario, senha); err != nil {
			return fmt.Errorf("usuário inválido: %w", err)
		}
		if len(turmaIDs) == 0 {
			return errors.New("atribua ao menos uma turma ao professor")
		}
		seen := make(map[uuid.UUID]struct{}, len(turmaIDs))
		for _, turmaID := range turmaIDs {
			if turmaID == uuid.Nil {
				return errors.New("identificador de turma inválido")
			}
			if _, ok := seen[turmaID]; ok {
				return errors.New("a mesma turma não pode ser atribuída mais de uma vez")
			}
			seen[turmaID] = struct{}{}
		}

		passwordHash, err := bcrypt.GenerateFromPassword([]byte(senha), bcrypt.DefaultCost)
		if err != nil {
			return fmt.Errorf("falha ao proteger senha do usuário: %w", err)
		}
		if err := tx.QueryRowxContext(ctx, `
			INSERT INTO usuario (nome, email, senha_hash, papel)
			VALUES ($1, $2, $3, $4)
			RETURNING id, ativo, criado_em`,
			usuario.Nome, usuario.Email, string(passwordHash), model.PapelProfessor,
		).Scan(&usuario.ID, &usuario.Ativo, &usuario.CriadoEm); err != nil {
			return fmt.Errorf("falha ao criar professor: %w", err)
		}
		for _, turmaID := range turmaIDs {
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO usuario_turma (usuario_id, turma_id)
				VALUES ($1, $2)`, usuario.ID, turmaID,
			); err != nil {
				return fmt.Errorf("falha ao atribuir turma %s ao professor: %w", turmaID, err)
			}
		}
		return nil
	}
}

func ListarUsuarios(ctx context.Context) ([]model.Usuario, error) {
	db, err := obterDB(ctx)
	if err != nil {
		return nil, err
	}
	usuarios := make([]model.Usuario, 0)
	if err := db.SelectContext(ctx, &usuarios, `
		SELECT id, nome, email, papel, ativo, criado_em
		FROM usuario
		WHERE ativo = TRUE AND email <> 'historico-avaliacoes@example.invalid'
		ORDER BY nome`); err != nil {
		return nil, fmt.Errorf("falha ao listar usuários: %w", err)
	}
	return usuarios, nil
}

func AutenticarUsuario(ctx context.Context, email, senha string) (model.Usuario, error) {
	db, err := obterDB(ctx)
	if err != nil {
		return model.Usuario{}, err
	}
	var credencial usuarioCredencial
	err = db.GetContext(ctx, &credencial, `
		SELECT id, nome, email, papel, ativo, criado_em, senha_hash
		FROM usuario
		WHERE lower(email) = lower($1)`, strings.TrimSpace(email))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			_ = bcrypt.CompareHashAndPassword([]byte("$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy"), []byte(senha))
			return model.Usuario{}, ErrCredenciaisInvalidas
		}
		return model.Usuario{}, fmt.Errorf("falha ao buscar usuário para autenticação: %w", err)
	}
	erroSenha := bcrypt.CompareHashAndPassword([]byte(credencial.SenhaHash), []byte(senha))
	if !credencial.Ativo || erroSenha != nil {
		return model.Usuario{}, ErrCredenciaisInvalidas
	}
	return credencial.Usuario, nil
}

func CriarSessao(ctx context.Context, usuarioID uuid.UUID) (string, time.Time, error) {
	db, err := obterDB(ctx)
	if err != nil {
		return "", time.Time{}, err
	}
	randomToken := make([]byte, 32)
	if _, err := rand.Read(randomToken); err != nil {
		return "", time.Time{}, fmt.Errorf("falha ao gerar token de sessão: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(randomToken)
	tokenHash := hashToken(token)
	expiraEm := time.Now().Add(duracaoSessao)
	if _, err := db.ExecContext(ctx, `DELETE FROM sessao_usuario WHERE expira_em <= CURRENT_TIMESTAMP`); err != nil {
		return "", time.Time{}, fmt.Errorf("falha ao remover sessões expiradas: %w", err)
	}
	result, err := db.ExecContext(ctx, `
		INSERT INTO sessao_usuario (token_hash, usuario_id, expira_em)
		SELECT $1, id, $2 FROM usuario WHERE id = $3 AND ativo = TRUE`,
		tokenHash, expiraEm, usuarioID,
	)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("falha ao criar sessão do usuário: %w", err)
	}
	afetadas, err := result.RowsAffected()
	if err != nil {
		return "", time.Time{}, fmt.Errorf("falha ao verificar criação da sessão do usuário: %w", err)
	}
	if afetadas == 0 {
		return "", time.Time{}, sql.ErrNoRows
	}
	return token, expiraEm, nil
}

func ResolverSessao(ctx context.Context, token string) (model.Usuario, error) {
	if token == "" || len(token) > 128 {
		return model.Usuario{}, sql.ErrNoRows
	}
	db, err := obterDB(ctx)
	if err != nil {
		return model.Usuario{}, err
	}
	var usuario model.Usuario
	err = db.GetContext(ctx, &usuario, `
		SELECT u.id, u.nome, u.email, u.papel, u.ativo, u.criado_em
		FROM sessao_usuario AS s
		JOIN usuario AS u ON u.id = s.usuario_id
		WHERE s.token_hash = $1 AND s.expira_em > CURRENT_TIMESTAMP
			AND u.ativo = TRUE`, hashToken(token))
	if err != nil {
		return model.Usuario{}, err
	}
	return usuario, nil
}

func RevogarSessao(ctx context.Context, token string) error {
	if token == "" || len(token) > 128 {
		return nil
	}
	db, err := obterDB(ctx)
	if err != nil {
		return err
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM sessao_usuario WHERE token_hash = $1`, hashToken(token)); err != nil {
		return fmt.Errorf("falha ao encerrar sessão do usuário: %w", err)
	}
	return nil
}

func ListarTurmasDoProfessor(ctx context.Context, usuarioID uuid.UUID) ([]model.Turma, error) {
	db, err := obterDB(ctx)
	if err != nil {
		return nil, err
	}
	turmas := make([]model.Turma, 0)
	query := selectTurmaAcademica + `
		JOIN usuario_turma AS ut ON ut.turma_id = t.id
		WHERE ut.usuario_id = $1
		ORDER BY t.ano_letivo DESC, t.nome`
	if err := db.SelectContext(ctx, &turmas, query, usuarioID); err != nil {
		return nil, fmt.Errorf("falha ao listar turmas do professor: %w", err)
	}
	return turmas, nil
}

func ProfessorAcessaTurma(ctx context.Context, usuarioID, turmaID uuid.UUID) (bool, error) {
	db, err := obterDB(ctx)
	if err != nil {
		return false, err
	}
	var permitido bool
	if err := db.GetContext(ctx, &permitido, `
		SELECT EXISTS (
			SELECT 1 FROM usuario_turma
			WHERE usuario_id = $1 AND turma_id = $2
		)`, usuarioID, turmaID,
	); err != nil {
		return false, fmt.Errorf("falha ao verificar acesso do professor à turma: %w", err)
	}
	return permitido, nil
}

func CriarAdministradorInicial(ctx context.Context, email, senha string) error {
	db, err := obterDB(ctx)
	if err != nil {
		return err
	}
	tx, err := db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("falha ao iniciar bootstrap do administrador: %w", err)
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(728341905)`); err != nil {
		return fmt.Errorf("falha ao bloquear bootstrap do administrador: %w", err)
	}
	var existe bool
	if err := tx.GetContext(ctx, &existe, `SELECT EXISTS (SELECT 1 FROM usuario WHERE papel = 'ADMIN')`); err != nil {
		return fmt.Errorf("falha ao verificar administrador inicial: %w", err)
	}
	if existe {
		return nil
	}
	if email == "" || senha == "" {
		return errors.New("nenhum administrador existe; configure BOOTSTRAP_ADMIN_EMAIL e BOOTSTRAP_ADMIN_PASSWORD para criar o primeiro")
	}

	administrador := model.Usuario{Nome: strings.TrimSpace(email), Email: strings.ToLower(strings.TrimSpace(email)), Papel: model.PapelAdmin}
	if err := domain.ValidarUsuario(administrador, senha); err != nil {
		return fmt.Errorf("credenciais do administrador inicial inválidas: %w", err)
	}
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(senha), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("falha ao proteger senha do administrador inicial: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO usuario (nome, email, senha_hash, papel)
		VALUES ($1, $2, $3, $4)`,
		administrador.Nome, administrador.Email, string(passwordHash), model.PapelAdmin,
	); err != nil {
		return fmt.Errorf("falha ao criar administrador inicial: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("falha ao confirmar administrador inicial: %w", err)
	}
	return nil
}

func hashToken(token string) string {
	hash := sha256.Sum256([]byte(token))
	return hex.EncodeToString(hash[:])
}
