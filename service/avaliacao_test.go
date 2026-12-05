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

func TestCriarAvaliacaoERegistrarNotas(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	admin, err := administradorParaTeste(ctx)
	if err != nil {
		t.Fatal(err)
	}

	avaliacao := model.Avaliacao{
		TurmaID:         uuid.MustParse("30000000-0000-0000-0000-000000000001"),
		DisciplinaID:    uuid.MustParse("40000000-0000-0000-0000-000000000001"),
		PeriodoLetivoID: uuid.MustParse("10000000-0000-0000-0000-000000000001"),
		Titulo:          "Atividade de teste",
		Tipo:            model.TipoAtividade,
		Peso:            1,
		NotaMaxima:      1000,
		DataAplicacao:   time.Date(2026, 3, 20, 12, 0, 0, 0, time.UTC),
	}
	if err := plataforma.Executar(ctx, CriarAvaliacao(&avaliacao, admin)); err != nil {
		t.Fatalf("CriarAvaliacao() retornou erro: %v", err)
	}

	valor := 875
	notas := []model.AlunoAvaliacao{{
		AlunoID:    uuid.MustParse("60000000-0000-0000-0000-000000000001"),
		Valor:      &valor,
		Observacao: "Boa participação.",
	}}
	if err := plataforma.Executar(ctx, RegistrarNotasAvaliacao(avaliacao.ID, admin, notas)); err != nil {
		t.Fatalf("RegistrarNotasAvaliacao() retornou erro: %v", err)
	}
	alunos, err := ListarAlunosAvaliacao(ctx, admin, avaliacao.ID)
	if err != nil {
		t.Fatalf("ListarAlunosAvaliacao() retornou erro: %v", err)
	}
	if len(alunos) != 2 || alunos[0].Valor == nil || *alunos[0].Valor != valor {
		t.Fatalf("alunos com nota inesperados: %#v", alunos)
	}

	avaliacoes, err := ListarAvaliacoes(ctx, admin)
	if err != nil {
		t.Fatalf("ListarAvaliacoes() retornou erro: %v", err)
	}
	encontrada := false
	for _, item := range avaliacoes {
		if item.ID == avaliacao.ID {
			encontrada = true
			if item.TurmaNome == "" || item.DisciplinaNome == "" || item.PeriodoNome == "" {
				t.Errorf("avaliação sem os nomes associados: %#v", item)
			}
		}
	}
	if !encontrada {
		t.Fatal("avaliação criada não apareceu na listagem")
	}
	var consolidado model.ConsolidadoPeriodo
	db, err := obterDB(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.GetContext(ctx, &consolidado, `
		SELECT aluno_id, disciplina_id, periodo_letivo_id, media_calculada, total_ausencias
		FROM consolidado_periodo
		WHERE aluno_id = $1 AND disciplina_id = $2 AND periodo_letivo_id = $3`,
		uuid.MustParse("60000000-0000-0000-0000-000000000001"),
		avaliacao.DisciplinaID,
		avaliacao.PeriodoLetivoID,
	); err != nil {
		t.Fatalf("buscar média consolidada: %v", err)
	}
	if consolidado.MediaCalculada != 825 {
		t.Errorf("média consolidada = %d; esperava 825", consolidado.MediaCalculada)
	}

	boletins, err := ListarBoletinsTurma(ctx, admin, avaliacao.TurmaID)
	if err != nil {
		t.Fatalf("ListarBoletinsTurma() retornou erro: %v", err)
	}
	if len(boletins) != 2 || boletins[0].StatusGeral != model.StatusEmAndamento {
		t.Fatalf("boletins inesperados: %#v", boletins)
	}

	notaAcimaDoMaximo := 1001
	err = plataforma.Executar(ctx, RegistrarNotasAvaliacao(avaliacao.ID, admin, []model.AlunoAvaliacao{{
		AlunoID: uuid.MustParse("60000000-0000-0000-0000-000000000002"),
		Valor:   &notaAcimaDoMaximo,
	}}))
	if err == nil {
		t.Fatal("nota acima da escala foi aceita")
	}
}

func TestProfessorSoAcessaTurmasAtribuidas(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	admin, err := administradorParaTeste(ctx)
	if err != nil {
		t.Fatal(err)
	}
	db, err := obterDB(ctx)
	if err != nil {
		t.Fatal(err)
	}
	outraTurmaID := uuid.New()
	if _, err := db.ExecContext(ctx, `
		INSERT INTO turma (
			id, instituicao_id, curso_id, etapa_id, nome, codigo, ano_letivo, turno, status
		) VALUES (
			$1, '90000000-0000-0000-0000-000000000001',
			'91000000-0000-0000-0000-000000000001',
			'92000000-0000-0000-0000-000000000001',
			'Turma sem professor', $2, 2026, 'MATUTINO', 'ATIVA'
		)`, outraTurmaID, "SEM-PROF-"+outraTurmaID.String()[:8],
	); err != nil {
		t.Fatalf("criar turma de teste: %v", err)
	}
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanupCancel()
		if _, err := db.ExecContext(cleanupCtx, `DELETE FROM turma WHERE id = $1`, outraTurmaID); err != nil {
			t.Errorf("remover turma de teste: %v", err)
		}
	})

	professor := model.Usuario{Nome: "Professor Teste", Email: "professor-" + uuid.NewString() + "@example.com"}
	if err := plataforma.Executar(ctx, CriarProfessor(
		&professor,
		"senha-segura-do-professor",
		[]uuid.UUID{uuid.MustParse("30000000-0000-0000-0000-000000000001")},
	)); err != nil {
		t.Fatalf("CriarProfessor() retornou erro: %v", err)
	}
	if professor.Papel != model.PapelProfessor || professor.ID == uuid.Nil {
		t.Fatalf("professor criado sem perfil ou identificador: %#v", professor)
	}
	turmas, err := ListarTurmasAvaliacao(ctx, professor)
	if err != nil || len(turmas) != 1 || turmas[0].ID != uuid.MustParse("30000000-0000-0000-0000-000000000001") {
		t.Fatalf("turmas do professor = %#v, erro = %v", turmas, err)
	}

	avaliacao := model.Avaliacao{
		TurmaID:         outraTurmaID,
		DisciplinaID:    uuid.MustParse("40000000-0000-0000-0000-000000000001"),
		PeriodoLetivoID: uuid.MustParse("10000000-0000-0000-0000-000000000001"),
		Titulo:          "Acesso não autorizado",
		Tipo:            model.TipoProva,
		Peso:            1,
		NotaMaxima:      1000,
		DataAplicacao:   time.Date(2026, 3, 20, 12, 0, 0, 0, time.UTC),
	}
	err = plataforma.Executar(ctx, CriarAvaliacao(&avaliacao, professor))
	if !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("avaliação em turma não atribuída retornou %v; esperava sql.ErrNoRows", err)
	}
	if admin.Papel != model.PapelAdmin {
		t.Fatalf("administrador de teste inválido: %#v", admin)
	}
}
