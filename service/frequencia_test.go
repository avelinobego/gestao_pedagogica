package service

import (
	"context"
	"testing"
	"time"

	"github.com/avelinobego/gestao_pedagogica/model"
	"github.com/avelinobego/gestao_pedagogica/shared/plataforma"
	"github.com/google/uuid"
)

func TestRegistrarChamadaEContabilizarAusencias(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	admin, err := administradorParaTeste(ctx)
	if err != nil {
		t.Fatal(err)
	}
	valorNota := 800
	if err := plataforma.Executar(ctx, RegistrarNotasAvaliacao(
		uuid.MustParse("20000000-0000-0000-0000-000000000001"),
		admin,
		[]model.AlunoAvaliacao{{
			AlunoID: uuid.MustParse("60000000-0000-0000-0000-000000000001"),
			Valor:   &valorNota,
		}},
	)); err != nil {
		t.Fatalf("preparar nota para consolidação de frequência: %v", err)
	}
	periodoID := uuid.MustParse("10000000-0000-0000-0000-000000000001")
	turmaID := uuid.MustParse("30000000-0000-0000-0000-000000000001")
	aluno1 := uuid.MustParse("60000000-0000-0000-0000-000000000001")
	aluno2 := uuid.MustParse("60000000-0000-0000-0000-000000000002")
	data := time.Date(2026, 3, 20, 0, 0, 0, 0, time.UTC)
	chamada := model.Frequencia{
		TurmaID: turmaID, PeriodoLetivoID: periodoID, DataAula: data, NumeroAula: 1,
	}
	alunos := []model.AlunoChamada{
		{AlunoID: aluno1, Situacao: model.FrequenciaAusenteJustificada, Observacao: "Atestado"},
		{AlunoID: aluno2, Situacao: model.FrequenciaPresente},
	}
	if err := plataforma.Executar(ctx, RegistrarChamada(chamada, admin, alunos)); err != nil {
		t.Fatalf("RegistrarChamada() retornou erro: %v", err)
	}

	aulas, ausencias, err := ContabilizarAusenciasPeriodo(ctx, aluno1, periodoID)
	if err != nil || aulas != 1 || ausencias != 1 {
		t.Fatalf("aluno com falta justificada: aulas=%d ausências=%d erro=%v", aulas, ausencias, err)
	}
	aulas, ausencias, err = ContabilizarAusenciasPeriodo(ctx, aluno2, periodoID)
	if err != nil || aulas != 1 || ausencias != 0 {
		t.Fatalf("aluno presente: aulas=%d ausências=%d erro=%v", aulas, ausencias, err)
	}

	chamada.NumeroAula = 2
	if err := plataforma.Executar(ctx, RegistrarChamada(chamada, admin, alunos[:1])); err == nil {
		t.Fatal("chamada parcial foi aceita")
	}

	alunos[0].Situacao = model.FrequenciaPresente
	alunos[0].Observacao = ""
	if err := plataforma.Executar(ctx, RegistrarChamada(chamada, admin, alunos)); err != nil {
		t.Fatalf("atualizar chamada: %v", err)
	}
	aulas, ausencias, err = ContabilizarAusenciasPeriodo(ctx, aluno1, periodoID)
	if err != nil || aulas != 2 || ausencias != 1 {
		t.Fatalf("atualização da chamada: aulas=%d ausências=%d erro=%v", aulas, ausencias, err)
	}
	db, err := obterDB(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var totalAusencias int
	if err := db.GetContext(ctx, &totalAusencias, `
		SELECT total_ausencias FROM consolidado_periodo
		WHERE aluno_id = $1 AND disciplina_id = $2 AND periodo_letivo_id = $3`,
		aluno1,
		uuid.MustParse("40000000-0000-0000-0000-000000000001"),
		periodoID,
	); err != nil {
		t.Fatalf("buscar ausências consolidadas: %v", err)
	}
	if totalAusencias != 1 {
		t.Fatalf("ausências consolidadas = %d; esperava 1", totalAusencias)
	}

	resumos, err := ListarResumosChamada(ctx, admin)
	if err != nil {
		t.Fatalf("ListarResumosChamada() retornou erro: %v", err)
	}
	if len(resumos) < 2 {
		t.Fatalf("resumos de chamadas = %d; esperava pelo menos 2", len(resumos))
	}
}
