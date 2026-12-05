package domain

import (
	"errors"
	"testing"

	"github.com/avelinobego/gestao_pedagogica/model"
	"github.com/google/uuid"
)

func TestSpecificationComposition(t *testing.T) {
	positive := SpecificationFunc[int](func(value int) bool { return value > 0 })
	even := SpecificationFunc[int](func(value int) bool { return value%2 == 0 })

	if !And[int](positive, even).IsSatisfiedBy(4) {
		t.Fatal("AND deveria aceitar valor positivo par")
	}
	if And[int](positive, even).IsSatisfiedBy(3) {
		t.Fatal("AND aceitou valor ímpar")
	}
	if !Or[int](positive, even).IsSatisfiedBy(-2) {
		t.Fatal("OR deveria aceitar valor par")
	}
	if !Not[int](positive).IsSatisfiedBy(0) {
		t.Fatal("NOT deveria inverter o resultado")
	}
}

func TestConsolidarStatusAvaliacao(t *testing.T) {
	for _, test := range []struct {
		statuses []model.StatusAvaliacao
		expected model.StatusAvaliacao
	}{
		{nil, model.StatusEmAndamento},
		{[]model.StatusAvaliacao{model.StatusAprovado, model.StatusEmAndamento}, model.StatusEmAndamento},
		{[]model.StatusAvaliacao{model.StatusAprovado, model.StatusRecuperacao}, model.StatusRecuperacao},
		{[]model.StatusAvaliacao{model.StatusReprovado, model.StatusAprovado}, model.StatusReprovado},
		{[]model.StatusAvaliacao{model.StatusRecuperacao, model.StatusReprovado}, model.StatusReprovado},
		{[]model.StatusAvaliacao{model.StatusAprovado, model.StatusAprovado}, model.StatusAprovado},
	} {
		if got := ConsolidarStatusAvaliacao(test.statuses); got != test.expected {
			t.Errorf("ConsolidarStatusAvaliacao(%v) = %s; esperado %s", test.statuses, got, test.expected)
		}
	}
}

func TestValidarPoliticaIncompletaRascunhoEInvalidaAtiva(t *testing.T) {
	politica := model.PoliticaAvaliacao{
		InstituicaoID: uuid.New(),
		AnoLetivo:     2026,
		Status:        model.StatusPoliticaRascunho,
	}
	if err := ValidarPoliticaAvaliacao(politica); err != nil {
		t.Fatalf("rascunho incompleto deveria ser permitido: %v", err)
	}
	politica.Status = model.StatusPoliticaAtiva
	if err := ValidarPoliticaAvaliacao(politica); !errors.Is(err, ErrPoliticaIncompleta) {
		t.Fatalf("política ativa incompleta retornou %v", err)
	}
}

func TestCalcularResultadoComPoliticaAtiva(t *testing.T) {
	politica := politicaValidaTeste()
	frequencia := 9500
	media := 800
	resultado, err := CalcularResultadoAvaliacao(politica, EntradaResultado{
		AnoFechado: true,
		Frequencia: &frequencia,
		Periodos:   []PeriodoParaCalculo{{Media: &media}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if resultado.Status != model.StatusAprovado || resultado.MediaFinal == nil || *resultado.MediaFinal != media {
		t.Fatalf("resultado aprovado inesperado: %#v", resultado)
	}
}

func TestCalcularResultadoAguardaFechamentoDadosERecuperacao(t *testing.T) {
	politica := politicaValidaTeste()
	frequencia := 9500
	media := 600

	casos := []struct {
		nome    string
		entrada EntradaResultado
		status  model.StatusAvaliacao
	}{
		{
			nome: "ano ainda aberto",
			entrada: EntradaResultado{
				Frequencia: &frequencia,
				Periodos:   []PeriodoParaCalculo{{Media: &media}},
			},
			status: model.StatusEmAndamento,
		},
		{
			nome: "dados de frequência ausentes",
			entrada: EntradaResultado{
				AnoFechado: true,
				Periodos:   []PeriodoParaCalculo{{Media: &media}},
			},
			status: model.StatusEmAndamento,
		},
		{
			nome: "período sem nota",
			entrada: EntradaResultado{
				AnoFechado: true,
				Frequencia: &frequencia,
				Periodos:   []PeriodoParaCalculo{{}},
			},
			status: model.StatusEmAndamento,
		},
		{
			nome: "aguarda recuperação anual",
			entrada: EntradaResultado{
				AnoFechado: true,
				Frequencia: &frequencia,
				Periodos:   []PeriodoParaCalculo{{Media: &media}},
			},
			status: model.StatusRecuperacao,
		},
	}
	politica.EscopoRecuperacao = model.RecuperacaoAnual
	for _, caso := range casos {
		t.Run(caso.nome, func(t *testing.T) {
			resultado, err := CalcularResultadoAvaliacao(politica, caso.entrada)
			if err != nil {
				t.Fatal(err)
			}
			if resultado.Status != caso.status {
				t.Fatalf("status = %s; esperado %s", resultado.Status, caso.status)
			}
		})
	}
}

func TestCalcularResultadoRecuperacaoAnualEPorPeriodo(t *testing.T) {
	politica := politicaValidaTeste()
	frequencia := 10000
	mediaAnual := 600
	notaRecuperacao := 900
	politica.EscopoRecuperacao = model.RecuperacaoAnual
	politica.FormulaRecuperacao = model.RecuperacaoMedia

	resultado, err := CalcularResultadoAvaliacao(politica, EntradaResultado{
		AnoFechado:       true,
		Frequencia:       &frequencia,
		Periodos:         []PeriodoParaCalculo{{Media: &mediaAnual}},
		RecuperacaoAnual: &notaRecuperacao,
	})
	if err != nil {
		t.Fatal(err)
	}
	if resultado.Status != model.StatusAprovado || resultado.MediaFinal == nil || *resultado.MediaFinal != 750 {
		t.Fatalf("resultado da recuperação anual inesperado: %#v", resultado)
	}

	primeiraMedia, segundaMedia := 600, 800
	politica.EscopoRecuperacao = model.RecuperacaoPorPeriodo
	*politica.MediaAprovacao = 750
	politica.FormulaRecuperacao = model.RecuperacaoMaiorNota
	entrada := EntradaResultado{
		AnoFechado: true,
		Frequencia: &frequencia,
		Periodos: []PeriodoParaCalculo{
			{ID: uuid.New(), Media: &primeiraMedia},
			{ID: uuid.New(), Media: &segundaMedia},
		},
	}
	resultado, err = CalcularResultadoAvaliacao(politica, entrada)
	if err != nil {
		t.Fatal(err)
	}
	if resultado.Status != model.StatusRecuperacao {
		t.Fatalf("status sem nota de recuperação = %s; esperado %s", resultado.Status, model.StatusRecuperacao)
	}
	entrada.Periodos[0].Recuperacao = &notaRecuperacao
	resultado, err = CalcularResultadoAvaliacao(politica, entrada)
	if err != nil {
		t.Fatal(err)
	}
	if resultado.Status != model.StatusAprovado || resultado.MediaFinal == nil || *resultado.MediaFinal != 850 {
		t.Fatalf("resultado da recuperação por período inesperado: %#v", resultado)
	}
}

func TestCalcularResultadoRecuperacaoPeriodoComMediaPonderada(t *testing.T) {
	politica := politicaValidaTeste()
	frequencia := 10000
	mediaAprovacao, mediaRecuperacao := 850, 500
	politica.MediaAprovacao = &mediaAprovacao
	politica.MediaMinimaRecuperacao = &mediaRecuperacao
	politica.EscopoRecuperacao = model.RecuperacaoPorPeriodo
	politica.MetodoMediaAnual = model.MediaPonderadaAvaliacoes
	politica.FormulaRecuperacao = model.RecuperacaoSubstitui
	mediaPrimeiro, mediaSegundo, recuperacao := 600, 900, 800

	resultado, err := CalcularResultadoAvaliacao(politica, EntradaResultado{
		AnoFechado: true,
		Frequencia: &frequencia,
		Periodos: []PeriodoParaCalculo{
			{Media: &mediaPrimeiro, Recuperacao: &recuperacao, Notas: []model.NotaPonderada{{Valor: 600, Peso: 1}}},
			{Media: &mediaSegundo, Notas: []model.NotaPonderada{{Valor: 900, Peso: 3}}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if resultado.Status != model.StatusAprovado || resultado.MediaFinal == nil || *resultado.MediaFinal != 875 {
		t.Fatalf("média ponderada após recuperação = %#v; esperado 875 e aprovado", resultado)
	}
}

func TestCalcularResultadoReprovaFrequenciaEValidacoesDeNota(t *testing.T) {
	politica := politicaValidaTeste()
	frequencia := 8000
	media := 900
	resultado, err := CalcularResultadoAvaliacao(politica, EntradaResultado{
		AnoFechado: true,
		Frequencia: &frequencia,
		Periodos:   []PeriodoParaCalculo{{Media: &media}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if resultado.Status != model.StatusReprovado {
		t.Fatalf("status = %s; esperado %s", resultado.Status, model.StatusReprovado)
	}

	notaInvalida := 1001
	politica.EscopoRecuperacao = model.RecuperacaoAnual
	media = 600
	frequencia = 9500
	_, err = CalcularResultadoAvaliacao(politica, EntradaResultado{
		AnoFechado:       true,
		Frequencia:       &frequencia,
		Periodos:         []PeriodoParaCalculo{{Media: &media}},
		RecuperacaoAnual: &notaInvalida,
	})
	if err == nil {
		t.Fatal("nota de recuperação acima da escala foi aceita")
	}
}

func politicaValidaTeste() model.PoliticaAvaliacao {
	mediaAprovacao := 700
	frequenciaMinima := 9000
	mediaRecuperacao := 500
	return model.PoliticaAvaliacao{
		InstituicaoID:          uuid.New(),
		AnoLetivo:              2026,
		Versao:                 1,
		MediaAprovacao:         &mediaAprovacao,
		FrequenciaMinima:       &frequenciaMinima,
		MediaMinimaRecuperacao: &mediaRecuperacao,
		EscopoRecuperacao:      model.RecuperacaoAnual,
		MetodoMediaAnual:       model.MediaDosPeriodos,
		FormulaRecuperacao:     model.RecuperacaoMaiorNota,
		Status:                 model.StatusPoliticaAtiva,
	}
}
