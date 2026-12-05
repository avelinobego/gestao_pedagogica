package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/avelinobego/gestao_pedagogica/domain"
	"github.com/avelinobego/gestao_pedagogica/model"
	"github.com/avelinobego/gestao_pedagogica/shared/plataforma"
	"github.com/google/uuid"
)

func TestPoliticaFechamentoRecuperacaoERecalculo(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	admin, err := administradorParaTeste(ctx)
	if err != nil {
		t.Fatal(err)
	}
	instituicaoID := uuid.MustParse("90000000-0000-0000-0000-000000000001")
	turmaID := uuid.MustParse("30000000-0000-0000-0000-000000000001")
	disciplinaID := uuid.MustParse("40000000-0000-0000-0000-000000000001")
	periodoID := uuid.MustParse("10000000-0000-0000-0000-000000000001")
	aluno1 := uuid.MustParse("60000000-0000-0000-0000-000000000001")
	aluno2 := uuid.MustParse("60000000-0000-0000-0000-000000000002")

	avaliacao := model.Avaliacao{
		TurmaID:         turmaID,
		DisciplinaID:    disciplinaID,
		PeriodoLetivoID: periodoID,
		Titulo:          "Política de recuperação " + uuid.NewString(),
		Tipo:            model.TipoProva,
		Peso:            1,
		NotaMaxima:      1000,
		DataAplicacao:   time.Date(2026, 4, 10, 12, 0, 0, 0, time.UTC),
	}
	if err := plataforma.Executar(ctx, CriarAvaliacao(&avaliacao, admin)); err != nil {
		t.Fatalf("criar avaliação: %v", err)
	}
	avaliacoes, err := ListarAvaliacoes(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range avaliacoes {
		if item.TurmaID != turmaID || item.DisciplinaID != disciplinaID || item.PeriodoLetivoID != periodoID {
			continue
		}
		for _, nota := range []struct {
			alunoID uuid.UUID
			valor   int
		}{{aluno1, 800}, {aluno2, 600}} {
			if err := plataforma.Executar(ctx, RegistrarNotasAvaliacao(
				item.ID, admin, []model.AlunoAvaliacao{{
					AlunoID: nota.alunoID, Valor: &nota.valor,
				}},
			)); err != nil {
				t.Fatalf("registrar nota de %s: %v", nota.alunoID, err)
			}
		}
	}

	if err := plataforma.Executar(ctx, RegistrarChamada(
		model.Frequencia{
			TurmaID: turmaID, PeriodoLetivoID: periodoID,
			DataAula: time.Date(2026, 4, 20, 0, 0, 0, 0, time.UTC), NumeroAula: 99,
		},
		admin,
		[]model.AlunoChamada{
			{AlunoID: aluno1, Situacao: model.FrequenciaPresente},
			{AlunoID: aluno2, Situacao: model.FrequenciaPresente},
		},
	)); err != nil {
		t.Fatalf("registrar frequência: %v", err)
	}

	mediaAprovacao, frequenciaMinima, mediaRecuperacao := 700, 0, 500
	politica := model.PoliticaAvaliacao{
		InstituicaoID:          instituicaoID,
		AnoLetivo:              2026,
		MediaAprovacao:         &mediaAprovacao,
		FrequenciaMinima:       &frequenciaMinima,
		MediaMinimaRecuperacao: &mediaRecuperacao,
		EscopoRecuperacao:      model.RecuperacaoAnual,
		MetodoMediaAnual:       model.MediaDosPeriodos,
		FormulaRecuperacao:     model.RecuperacaoMaiorNota,
	}
	if err := plataforma.Executar(ctx, CriarVersaoPoliticaAvaliacao(&politica, admin)); err != nil {
		t.Fatalf("criar rascunho da política: %v", err)
	}
	if politica.Versao != 1 || politica.ID == uuid.Nil {
		t.Fatalf("versão criada inesperada: %#v", politica)
	}
	if err := plataforma.Executar(ctx, AtivarPoliticaAvaliacao(politica.ID, admin)); err != nil {
		t.Fatalf("ativar política: %v", err)
	}
	if err := plataforma.Executar(ctx, FecharAnoLetivo(instituicaoID, 2026, admin)); err != nil {
		t.Fatalf("fechar ano letivo: %v", err)
	}

	var resultado struct {
		Status model.StatusAvaliacao `db:"status"`
		Media  int                   `db:"media_final"`
	}
	db, err := obterDB(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.GetContext(ctx, &resultado, `
		SELECT status, media_final FROM resultado_academico
		WHERE turma_id = $1 AND aluno_id = $2 AND disciplina_id = $3
		ORDER BY calculado_em DESC, id DESC LIMIT 1`,
		turmaID, aluno1, disciplinaID,
	); err != nil {
		t.Fatalf("buscar resultado aprovado: %v", err)
	}
	if resultado.Status != model.StatusAprovado || resultado.Media != 800 {
		t.Fatalf("resultado regular inesperado: %#v", resultado)
	}

	if err := db.GetContext(ctx, &resultado, `
		SELECT status, media_final FROM resultado_academico
		WHERE turma_id = $1 AND aluno_id = $2 AND disciplina_id = $3
		ORDER BY calculado_em DESC, id DESC LIMIT 1`,
		turmaID, aluno2, disciplinaID,
	); err != nil {
		t.Fatalf("buscar resultado pendente de recuperação: %v", err)
	}
	if resultado.Status != model.StatusRecuperacao {
		t.Fatalf("status antes da recuperação = %s; esperado %s", resultado.Status, model.StatusRecuperacao)
	}

	if err := plataforma.Executar(ctx, RegistrarNotaRecuperacao(model.NotaRecuperacao{
		TurmaID: turmaID, AlunoID: aluno2, DisciplinaID: disciplinaID, Valor: 900,
	}, admin)); err != nil {
		t.Fatalf("registrar recuperação: %v", err)
	}
	if err := db.GetContext(ctx, &resultado, `
		SELECT status, media_final FROM resultado_academico
		WHERE turma_id = $1 AND aluno_id = $2 AND disciplina_id = $3
		ORDER BY calculado_em DESC, id DESC LIMIT 1`,
		turmaID, aluno2, disciplinaID,
	); err != nil {
		t.Fatalf("buscar resultado após recuperação: %v", err)
	}
	if resultado.Status != model.StatusAprovado || resultado.Media != 900 {
		t.Fatalf("resultado após recuperação inesperado: %#v", resultado)
	}
	var statusGeral model.StatusAvaliacao
	if err := db.GetContext(ctx, &statusGeral, `
		SELECT status FROM resultado_geral_academico
		WHERE turma_id = $1 AND aluno_id = $2
		ORDER BY sequencia DESC LIMIT 1`,
		turmaID, aluno2,
	); err != nil {
		t.Fatalf("buscar resultado geral: %v", err)
	}
	if statusGeral != model.StatusEmAndamento {
		t.Fatalf("status geral = %s; esperado %s, pois há disciplina sem avaliações em todos os períodos", statusGeral, model.StatusEmAndamento)
	}
	boletins, err := ListarBoletinsTurma(ctx, admin, turmaID)
	if err != nil {
		t.Fatalf("listar boletins após recuperação: %v", err)
	}
	var resumo *model.DisciplinaResumo
	for i := range boletins {
		if boletins[i].AlunoID != aluno2 {
			continue
		}
		for j := range boletins[i].Disciplinas {
			if boletins[i].Disciplinas[j].DisciplinaID == disciplinaID {
				resumo = &boletins[i].Disciplinas[j]
				break
			}
		}
	}
	if resumo == nil || resumo.Status != model.StatusAprovado ||
		resumo.NotaRecuperacao == nil || *resumo.NotaRecuperacao != 900 ||
		resumo.MediaFinal == nil || *resumo.MediaFinal != 900 || resumo.VersaoPolitica != 1 {
		t.Fatalf("boletim não refletiu recuperação e versão da política: %#v", resumo)
	}

	var historico int
	if err := db.GetContext(ctx, &historico, `
		SELECT COUNT(*) FROM resultado_academico
		WHERE turma_id = $1 AND aluno_id = $2 AND disciplina_id = $3`,
		turmaID, aluno2, disciplinaID,
	); err != nil {
		t.Fatal(err)
	}
	if historico < 2 {
		t.Fatalf("resultados recalculados não preservaram histórico: %d", historico)
	}

	politicaIncompleta := model.PoliticaAvaliacao{InstituicaoID: instituicaoID, AnoLetivo: 2026}
	if err := plataforma.Executar(ctx, CriarVersaoPoliticaAvaliacao(&politicaIncompleta, admin)); err != nil {
		t.Fatalf("criar rascunho incompleto: %v", err)
	}
	if err := plataforma.Executar(ctx, AtivarPoliticaAvaliacao(politicaIncompleta.ID, admin)); !errors.Is(err, domain.ErrPoliticaIncompleta) {
		t.Fatalf("ativação incompleta retornou %v", err)
	}
}
