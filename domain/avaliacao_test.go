package domain

import (
	"errors"
	"testing"
	"time"

	"github.com/avelinobego/gestao_pedagogica/model"
	"github.com/google/uuid"
)

func avaliacaoValidaTeste() model.Avaliacao {
	return model.Avaliacao{
		TurmaID:         uuid.New(),
		DisciplinaID:    uuid.New(),
		PeriodoLetivoID: uuid.New(),
		Titulo:          "Prova de matemática",
		Tipo:            model.TipoProva,
		Peso:            1,
		NotaMaxima:      1000,
		DataAplicacao:   time.Date(2026, 3, 20, 8, 0, 0, 0, time.UTC),
	}
}

func TestValidarAvaliacao(t *testing.T) {
	testes := []struct {
		nome       string
		alterar    func(*model.Avaliacao)
		esperaErro bool
	}{
		{nome: "válida"},
		{nome: "peso zero", alterar: func(a *model.Avaliacao) { a.Peso = 0 }, esperaErro: true},
		{nome: "nota máxima acima da escala", alterar: func(a *model.Avaliacao) { a.NotaMaxima = 1001 }, esperaErro: true},
		{nome: "tipo inválido", alterar: func(a *model.Avaliacao) { a.Tipo = "OUTRA" }, esperaErro: true},
		{nome: "turma ausente", alterar: func(a *model.Avaliacao) { a.TurmaID = uuid.Nil }, esperaErro: true},
	}

	for _, tt := range testes {
		t.Run(tt.nome, func(t *testing.T) {
			avaliacao := avaliacaoValidaTeste()
			if tt.alterar != nil {
				tt.alterar(&avaliacao)
			}
			err := ValidarAvaliacao(avaliacao)
			if (err != nil) != tt.esperaErro {
				t.Fatalf("ValidarAvaliacao() erro = %v, esperaErro %v", err, tt.esperaErro)
			}
		})
	}
}

func TestValidarNota(t *testing.T) {
	avaliacao := avaliacaoValidaTeste()
	for _, tt := range []struct {
		valor      int
		esperaErro bool
	}{
		{valor: 0},
		{valor: 1000},
		{valor: -1, esperaErro: true},
		{valor: 1001, esperaErro: true},
	} {
		err := ValidarNota(avaliacao, tt.valor)
		if (err != nil) != tt.esperaErro {
			t.Errorf("ValidarNota(%d) erro = %v, esperaErro %v", tt.valor, err, tt.esperaErro)
		}
	}
}

func TestCalcularMediaPonderada(t *testing.T) {
	media, err := CalcularMediaPonderada([]model.NotaPonderada{
		{Valor: 800, Peso: 2},
		{Valor: 900, Peso: 1},
	})
	if err != nil {
		t.Fatal(err)
	}
	if media != 833 {
		t.Fatalf("média ponderada = %d; esperava 833", media)
	}
	if _, err := CalcularMediaPonderada(nil); !errors.Is(err, ErrSemAvaliacoes) {
		t.Fatalf("média sem avaliações retornou %v; esperava ErrSemAvaliacoes", err)
	}
	if _, err := CalcularMediaPonderada([]model.NotaPonderada{{Valor: 1001, Peso: 1}}); err == nil {
		t.Fatal("nota acima da escala foi aceita no cálculo")
	}
	if _, err := CalcularMediaPonderada([]model.NotaPonderada{{Valor: 500, Peso: 0}}); err == nil {
		t.Fatal("peso zero foi aceito no cálculo")
	}
}
