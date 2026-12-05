package plataforma_test

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/avelinobego/gestao_pedagogica/model"
	"github.com/avelinobego/gestao_pedagogica/shared/plataforma"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

func inicializarBancoDeTeste(t *testing.T) {
	t.Helper()
	if testing.Short() {
		t.Skip("skipping database integration test in short mode")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := plataforma.GetDB(ctx); err != nil {
		t.Fatalf("banco de teste não inicializado: %v", err)
	}
}

func TestConexao(t *testing.T) {
	inicializarBancoDeTeste(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	db, err := plataforma.GetDB(ctx)
	if err != nil {
		t.Fatalf("GetDB() retornou erro: %v", err)
	}
	if err := db.PingContext(ctx); err != nil {
		t.Fatalf("PingContext() retornou erro: %v", err)
	}
}

func TestTransacao(t *testing.T) {
	inicializarBancoDeTeste(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	handler := func(tx *sqlx.Tx, ctx context.Context) error {
		var valor int
		return tx.GetContext(ctx, &valor, "SELECT 1")
	}
	if err := plataforma.Executar(ctx, handler); err != nil {
		t.Fatalf("Executar() retornou erro: %v", err)
	}
}

func TestIntegridadeMigracaoAvaliacao(t *testing.T) {
	inicializarBancoDeTeste(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	db, err := plataforma.GetDB(ctx)
	if err != nil {
		t.Fatalf("GetDB() retornou erro: %v", err)
	}

	var periodo model.PeriodoLetivo
	if err := db.GetContext(ctx, &periodo, `
		SELECT id, nome, ordem, ano_letivo, data_inicio, data_fim
		FROM periodo_letivo
		WHERE id = $1`, "10000000-0000-0000-0000-000000000001",
	); err != nil {
		t.Fatalf("buscar período letivo: %v", err)
	}
	if periodo.AnoLetivo != 2026 {
		t.Fatalf("ano letivo = %d, esperava 2026", periodo.AnoLetivo)
	}

	tx, err := db.BeginTxx(ctx, nil)
	if err != nil {
		t.Fatalf("iniciar transação: %v", err)
	}
	defer tx.Rollback()

	avaliacaoID := uuid.New()
	_, err = tx.ExecContext(ctx, `
		INSERT INTO avaliacao (
			id, turma_id, disciplina_id, periodo_letivo_id, titulo, tipo, peso,
			nota_maxima, data_aplicacao
		) VALUES (
			$1, $2, $3, $4, 'Avaliação de limite', 'PROVA', 1, 500, '2026-03-20 12:00:00+00'
		)`,
		avaliacaoID,
		"30000000-0000-0000-0000-000000000001",
		"40000000-0000-0000-0000-000000000001",
		"10000000-0000-0000-0000-000000000001",
	)
	if err != nil {
		t.Fatalf("inserir avaliação válida: %v", err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO nota_registro (avaliacao_id, aluno_id, valor, lancado_por)
		VALUES ($1, $2, 501, $3)`,
		avaliacaoID,
		"60000000-0000-0000-0000-000000000001",
		uuid.New(),
	); err == nil {
		t.Fatal("nota acima do máximo da avaliação foi aceita")
	}
	tx.Rollback()

	tx, err = db.BeginTxx(ctx, nil)
	if err != nil {
		t.Fatalf("iniciar transação para migrations: %v", err)
	}
	defer tx.Rollback()

	for _, nome := range []string{
		"000009_politica_resultados.down.sql",
		"000006_integridade_avaliacao.down.sql",
		"000006_integridade_avaliacao.up.sql",
		"000008_frequencia.down.sql",
		"000007_usuarios_sessoes.down.sql",
		"000007_usuarios_sessoes.up.sql",
		"000008_frequencia.up.sql",
		"000009_politica_resultados.up.sql",
	} {
		migration, err := lerMigrationTeste(nome)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.ExecContext(ctx, string(migration)); err != nil {
			t.Fatalf("executar %s: %v", nome, err)
		}
	}
}

func lerMigrationTeste(nome string) ([]byte, error) {
	_, arquivo, _, ok := runtime.Caller(0)
	if !ok {
		return nil, os.ErrNotExist
	}
	caminho := filepath.Join(filepath.Dir(arquivo), "migrations", nome)
	return os.ReadFile(caminho)
}
