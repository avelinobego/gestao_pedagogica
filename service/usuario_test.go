package service

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/avelinobego/gestao_pedagogica/model"
	"github.com/avelinobego/gestao_pedagogica/shared/plataforma"
	"github.com/google/uuid"
)

func TestBootstrapAutenticacaoESessao(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := plataforma.GetDB(ctx); err != nil {
		t.Fatalf("banco de teste não inicializado: %v", err)
	}

	db, err := obterDB(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var jaExiste bool
	if err := db.GetContext(ctx, &jaExiste, `SELECT EXISTS (SELECT 1 FROM usuario WHERE papel = 'ADMIN')`); err != nil {
		t.Fatal(err)
	}
	email := "admin-bootstrap@example.com"
	senha := "uma-senha-segura-2026"
	if err := CriarAdministradorInicial(ctx, email, senha); err != nil {
		t.Fatalf("CriarAdministradorInicial() retornou erro: %v", err)
	}
	var usuario model.Usuario
	if jaExiste {
		var quantidade int
		if err := db.GetContext(ctx, &quantidade, `SELECT count(*) FROM usuario WHERE papel = 'ADMIN'`); err != nil {
			t.Fatal(err)
		}
		if quantidade == 0 {
			t.Fatal("bootstrap substituiu o administrador existente")
		}
		if err := db.GetContext(ctx, &usuario, `
			SELECT id, nome, email, papel, ativo, criado_em
			FROM usuario WHERE papel = 'ADMIN' AND ativo = TRUE
			ORDER BY criado_em LIMIT 1`); err != nil {
			t.Fatal(err)
		}
	} else {
		var err error
		usuario, err = AutenticarUsuario(ctx, email, senha)
		if err != nil {
			t.Fatalf("AutenticarUsuario() retornou erro: %v", err)
		}
		if usuario.Papel != model.PapelAdmin || usuario.Email != email {
			t.Fatalf("usuário autenticado inesperado: %#v", usuario)
		}
		if _, err := AutenticarUsuario(ctx, email, "senha-incorreta"); !errors.Is(err, ErrCredenciaisInvalidas) {
			t.Fatalf("senha incorreta retornou erro %v; esperava ErrCredenciaisInvalidas", err)
		}
	}

	token, expiraEm, err := CriarSessao(ctx, usuario.ID)
	if err != nil {
		t.Fatalf("CriarSessao() retornou erro: %v", err)
	}
	if expiraEm.Before(time.Now()) || token == "" {
		t.Fatal("sessão criada sem token ou já expirada")
	}
	resolvido, err := ResolverSessao(ctx, token)
	if err != nil || resolvido.ID != usuario.ID {
		t.Fatalf("ResolverSessao() = %#v, %v", resolvido, err)
	}
	if err := RevogarSessao(ctx, token); err != nil {
		t.Fatalf("RevogarSessao() retornou erro: %v", err)
	}
	if _, err := ResolverSessao(ctx, token); err == nil {
		t.Fatal("sessão revogada continuou ativa")
	}

	if err := CriarAdministradorInicial(ctx, "outro@example.com", "nao-deve-substituir"); err != nil {
		t.Fatalf("bootstrap subsequente deve ser inócuo: %v", err)
	}
	var quantidade int
	if err := db.GetContext(ctx, &quantidade, `SELECT count(*) FROM usuario WHERE papel = 'ADMIN'`); err != nil {
		t.Fatal(err)
	}
	if quantidade != 1 {
		t.Fatalf("administradores = %d; esperado 1", quantidade)
	}
}

func administradorParaTeste(ctx context.Context) (model.Usuario, error) {
	db, err := obterDB(ctx)
	if err != nil {
		return model.Usuario{}, err
	}
	var usuario model.Usuario
	err = db.GetContext(ctx, &usuario, `
		SELECT id, nome, email, papel, ativo, criado_em
		FROM usuario WHERE papel = 'ADMIN' AND ativo = TRUE
		ORDER BY criado_em LIMIT 1`)
	if errors.Is(err, sql.ErrNoRows) {
		if err := CriarAdministradorInicial(ctx, "service-test-admin@example.com", "senha-de-teste-segura"); err != nil {
			return model.Usuario{}, err
		}
		err = db.GetContext(ctx, &usuario, `
			SELECT id, nome, email, papel, ativo, criado_em
			FROM usuario WHERE papel = 'ADMIN' AND ativo = TRUE
			ORDER BY criado_em LIMIT 1`)
	}
	return usuario, err
}

func TestCriarSessaoRejeitaUsuarioInexistente(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, _, err := CriarSessao(ctx, uuid.New()); err == nil {
		t.Fatal("CriarSessao() aceitou usuário inexistente")
	}
}
