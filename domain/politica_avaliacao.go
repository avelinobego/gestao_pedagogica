package domain

import (
	"errors"
	"fmt"

	"github.com/avelinobego/gestao_pedagogica/model"
	"github.com/google/uuid"
)

var ErrPoliticaIncompleta = errors.New("política de avaliação incompleta")

type PeriodoParaCalculo struct {
	ID          uuid.UUID
	Media       *int
	Notas       []model.NotaPonderada
	Recuperacao *int
}

type EntradaResultado struct {
	AnoFechado       bool
	Frequencia       *int
	Periodos         []PeriodoParaCalculo
	RecuperacaoAnual *int
}

type CalculoResultado struct {
	MediaRegular    *int
	Frequencia      *int
	NotaRecuperacao *int
	MediaFinal      *int
	MediasPeriodos  []PeriodoParaCalculo
	Status          model.StatusAvaliacao
}

type criterioAprovacao struct {
	media      int
	frequencia int
}

type criterioElegibilidade struct {
	media            int
	mediaMinima      int
	mediaMaxima      int
	frequencia       int
	frequenciaMinima int
}

func ValidarPoliticaAvaliacao(politica model.PoliticaAvaliacao) error {
	if politica.InstituicaoID == uuid.Nil {
		return errors.New("instituição da política é obrigatória")
	}
	if politica.AnoLetivo < 2000 {
		return errors.New("ano letivo deve ser igual ou posterior a 2000")
	}
	if politica.Versao < 0 {
		return errors.New("versão da política não pode ser negativa")
	}
	if politica.Status != "" && politica.Status != model.StatusPoliticaRascunho &&
		politica.Status != model.StatusPoliticaAtiva && politica.Status != model.StatusPoliticaArquivada {
		return errors.New("status da política inválido")
	}
	if politica.MediaAprovacao != nil && (*politica.MediaAprovacao < 1 || *politica.MediaAprovacao > NotaMaximaEscala) {
		return errors.New("média mínima de aprovação deve estar entre 0,01 e 10,00")
	}
	if politica.FrequenciaMinima != nil && (*politica.FrequenciaMinima < 0 || *politica.FrequenciaMinima > 10000) {
		return errors.New("frequência mínima deve estar entre 0,00% e 100,00%")
	}
	if politica.MediaMinimaRecuperacao != nil &&
		(*politica.MediaMinimaRecuperacao < 0 || *politica.MediaMinimaRecuperacao > NotaMaximaEscala) {
		return errors.New("média mínima para recuperação deve estar entre 0,00 e 10,00")
	}
	if politica.EscopoRecuperacao != "" && politica.EscopoRecuperacao != model.RecuperacaoPorPeriodo &&
		politica.EscopoRecuperacao != model.RecuperacaoAnual {
		return errors.New("escopo da recuperação inválido")
	}
	if politica.MetodoMediaAnual != "" && politica.MetodoMediaAnual != model.MediaDosPeriodos &&
		politica.MetodoMediaAnual != model.MediaPonderadaAvaliacoes {
		return errors.New("método de cálculo da média anual inválido")
	}
	if politica.FormulaRecuperacao != "" && politica.FormulaRecuperacao != model.RecuperacaoMaiorNota &&
		politica.FormulaRecuperacao != model.RecuperacaoMedia && politica.FormulaRecuperacao != model.RecuperacaoSubstitui {
		return errors.New("fórmula de recuperação inválida")
	}
	if politica.Status == model.StatusPoliticaAtiva {
		if err := validarPoliticaCompleta(politica); err != nil {
			return err
		}
	}
	return nil
}

func ValidarNotaRecuperacao(nota model.NotaRecuperacao, politica model.PoliticaAvaliacao) error {
	if politica.Status != model.StatusPoliticaAtiva {
		return errors.New("a política de avaliação não está ativa")
	}
	if err := validarPoliticaCompleta(politica); err != nil {
		return err
	}
	if nota.TurmaID == uuid.Nil || nota.AlunoID == uuid.Nil || nota.DisciplinaID == uuid.Nil {
		return errors.New("turma, aluno e disciplina da recuperação são obrigatórios")
	}
	if nota.Valor < 0 || nota.Valor > NotaMaximaEscala {
		return errors.New("nota de recuperação deve estar entre 0,00 e 10,00")
	}
	if len(nota.Observacao) > 2000 {
		return errors.New("observação da recuperação deve ter até 2.000 caracteres")
	}
	if politica.EscopoRecuperacao == model.RecuperacaoAnual && nota.PeriodoLetivoID != nil {
		return errors.New("a política exige recuperação anual, sem período específico")
	}
	if politica.EscopoRecuperacao == model.RecuperacaoPorPeriodo && nota.PeriodoLetivoID == nil {
		return errors.New("a política exige recuperação vinculada a um período")
	}
	return nil
}

func ElegivelParaRecuperacao(politica model.PoliticaAvaliacao, media, frequencia int) bool {
	if politica.MediaAprovacao == nil || politica.MediaMinimaRecuperacao == nil ||
		politica.FrequenciaMinima == nil {
		return false
	}
	return specificationElegibilidade(
		media, frequencia,
		*politica.MediaMinimaRecuperacao, *politica.MediaAprovacao,
		*politica.FrequenciaMinima,
	)
}

func ConsolidarStatusAvaliacao(statuses []model.StatusAvaliacao) model.StatusAvaliacao {
	if len(statuses) == 0 {
		return model.StatusEmAndamento
	}
	for _, status := range statuses {
		if status == model.StatusEmAndamento {
			return model.StatusEmAndamento
		}
	}
	for _, status := range statuses {
		if status == model.StatusReprovado {
			return model.StatusReprovado
		}
	}
	for _, status := range statuses {
		if status == model.StatusRecuperacao {
			return model.StatusRecuperacao
		}
	}
	for _, status := range statuses {
		if status != model.StatusAprovado {
			return model.StatusEmAndamento
		}
	}
	return model.StatusAprovado
}

func validarPoliticaCompleta(politica model.PoliticaAvaliacao) error {
	if politica.MediaAprovacao == nil || politica.FrequenciaMinima == nil ||
		politica.MediaMinimaRecuperacao == nil || politica.EscopoRecuperacao == "" ||
		politica.MetodoMediaAnual == "" || politica.FormulaRecuperacao == "" {
		return ErrPoliticaIncompleta
	}
	if *politica.MediaMinimaRecuperacao >= *politica.MediaAprovacao {
		return errors.New("média mínima para recuperação deve ser menor que a média de aprovação")
	}
	return nil
}

func CalcularResultadoAvaliacao(
	politica model.PoliticaAvaliacao,
	entrada EntradaResultado,
) (CalculoResultado, error) {
	resultado := CalculoResultado{Status: model.StatusEmAndamento}
	if !entrada.AnoFechado {
		return resultado, nil
	}
	if err := validarPoliticaCompleta(politica); err != nil {
		return resultado, err
	}
	if entrada.Frequencia == nil || len(entrada.Periodos) == 0 {
		return resultado, nil
	}
	if *entrada.Frequencia < 0 || *entrada.Frequencia > 10000 {
		return resultado, errors.New("frequência calculada fora do intervalo permitido")
	}
	for _, periodo := range entrada.Periodos {
		if periodo.Media == nil {
			return resultado, nil
		}
		if *periodo.Media < 0 || *periodo.Media > NotaMaximaEscala {
			return resultado, errors.New("média de período fora da escala permitida")
		}
	}

	resultado.Frequencia = cloneInt(entrada.Frequencia)
	resultado.MediasPeriodos = clonePeriodos(entrada.Periodos)
	mediaRegular, err := calcularMediaAnual(politica.MetodoMediaAnual, entrada.Periodos)
	if err != nil {
		return resultado, err
	}
	resultado.MediaRegular = &mediaRegular
	resultado.MediaFinal = cloneInt(&mediaRegular)

	criterioAprovado := And[criterioAprovacao](
		SpecificationFunc[criterioAprovacao](func(c criterioAprovacao) bool {
			return c.media >= *politica.MediaAprovacao
		}),
		SpecificationFunc[criterioAprovacao](func(c criterioAprovacao) bool {
			return c.frequencia >= *politica.FrequenciaMinima
		}),
	)
	if criterioAprovado.IsSatisfiedBy(criterioAprovacao{
		media: mediaRegular, frequencia: *entrada.Frequencia,
	}) {
		resultado.Status = model.StatusAprovado
		return resultado, nil
	}

	if *entrada.Frequencia < *politica.FrequenciaMinima {
		resultado.Status = model.StatusReprovado
		return resultado, nil
	}

	switch politica.EscopoRecuperacao {
	case model.RecuperacaoAnual:
		elegivel := specificationElegibilidade(
			mediaRegular, *entrada.Frequencia,
			*politica.MediaMinimaRecuperacao, *politica.MediaAprovacao,
			*politica.FrequenciaMinima,
		)
		if !elegivel {
			resultado.Status = model.StatusReprovado
			return resultado, nil
		}
		if entrada.RecuperacaoAnual == nil {
			resultado.Status = model.StatusRecuperacao
			return resultado, nil
		}
		if err := validarNotaRecuperacao(*entrada.RecuperacaoAnual); err != nil {
			return resultado, err
		}
		notaRecuperacao := *entrada.RecuperacaoAnual
		mediaFinal, err := combinarNotas(mediaRegular, notaRecuperacao, politica.FormulaRecuperacao)
		if err != nil {
			return resultado, err
		}
		resultado.NotaRecuperacao = &notaRecuperacao
		resultado.MediaFinal = &mediaFinal
		if mediaFinal >= *politica.MediaAprovacao {
			resultado.Status = model.StatusAprovado
		} else {
			resultado.Status = model.StatusReprovado
		}
	case model.RecuperacaoPorPeriodo:
		precisaRecuperacao := false
		for i := range resultado.MediasPeriodos {
			mediaPeriodo := *resultado.MediasPeriodos[i].Media
			if !specificationElegibilidade(
				mediaPeriodo, *entrada.Frequencia,
				*politica.MediaMinimaRecuperacao, *politica.MediaAprovacao,
				*politica.FrequenciaMinima,
			) {
				continue
			}
			precisaRecuperacao = true
			if resultado.MediasPeriodos[i].Recuperacao == nil {
				resultado.Status = model.StatusRecuperacao
				return resultado, nil
			}
			mediaAtualizada, err := combinarNotas(
				mediaPeriodo, *resultado.MediasPeriodos[i].Recuperacao, politica.FormulaRecuperacao,
			)
			if err != nil {
				return resultado, err
			}
			resultado.MediasPeriodos[i].Media = &mediaAtualizada
		}
		if precisaRecuperacao {
			mediaFinal, err := calcularMediaAnualAjustada(politica.MetodoMediaAnual, resultado.MediasPeriodos)
			if err != nil {
				return resultado, err
			}
			resultado.MediaFinal = &mediaFinal
		}
		if *resultado.MediaFinal >= *politica.MediaAprovacao {
			resultado.Status = model.StatusAprovado
		} else {
			resultado.Status = model.StatusReprovado
		}
	default:
		return resultado, errors.New("escopo da recuperação inválido")
	}
	return resultado, nil
}

func specificationElegibilidade(media, frequencia, mediaMinima, mediaAprovacao, frequenciaMinima int) bool {
	return And[criterioElegibilidade](
		SpecificationFunc[criterioElegibilidade](func(c criterioElegibilidade) bool {
			return c.media >= c.mediaMinima && c.media < c.mediaMaxima
		}),
		SpecificationFunc[criterioElegibilidade](func(c criterioElegibilidade) bool {
			return c.frequencia >= c.frequenciaMinima
		}),
	).IsSatisfiedBy(criterioElegibilidade{
		media: media, mediaMinima: mediaMinima, mediaMaxima: mediaAprovacao,
		frequencia: frequencia, frequenciaMinima: frequenciaMinima,
	})
}

func calcularMediaAnual(metodo model.MetodoMediaAnual, periodos []PeriodoParaCalculo) (int, error) {
	switch metodo {
	case model.MediaDosPeriodos:
		var soma int64
		for _, periodo := range periodos {
			soma += int64(*periodo.Media)
		}
		return int((soma + int64(len(periodos))/2) / int64(len(periodos))), nil
	case model.MediaPonderadaAvaliacoes:
		notas := make([]model.NotaPonderada, 0)
		for _, periodo := range periodos {
			notas = append(notas, periodo.Notas...)
		}
		return CalcularMediaPonderada(notas)
	default:
		return 0, errors.New("método de cálculo da média anual inválido")
	}
}

func calcularMediaAnualAjustada(
	metodo model.MetodoMediaAnual,
	periodos []PeriodoParaCalculo,
) (int, error) {
	if metodo == model.MediaDosPeriodos {
		return calcularMediaAnual(metodo, periodos)
	}
	if metodo != model.MediaPonderadaAvaliacoes {
		return 0, errors.New("método de cálculo da média anual inválido")
	}
	notas := make([]model.NotaPonderada, 0, len(periodos))
	for _, periodo := range periodos {
		var pesoTotal int
		for _, nota := range periodo.Notas {
			pesoTotal += nota.Peso
		}
		if pesoTotal <= 0 {
			return 0, ErrSemAvaliacoes
		}
		notas = append(notas, model.NotaPonderada{Valor: *periodo.Media, Peso: pesoTotal})
	}
	return CalcularMediaPonderada(notas)
}

func combinarNotas(media, recuperacao int, formula model.FormulaRecuperacao) (int, error) {
	if err := validarNotaRecuperacao(recuperacao); err != nil {
		return 0, err
	}
	switch formula {
	case model.RecuperacaoMaiorNota:
		if recuperacao > media {
			return recuperacao, nil
		}
		return media, nil
	case model.RecuperacaoMedia:
		return (media + recuperacao + 1) / 2, nil
	case model.RecuperacaoSubstitui:
		return recuperacao, nil
	default:
		return 0, errors.New("fórmula de recuperação inválida")
	}
}

func validarNotaRecuperacao(nota int) error {
	if nota < 0 || nota > NotaMaximaEscala {
		return fmt.Errorf("nota de recuperação deve estar entre 0,00 e 10,00")
	}
	return nil
}

func cloneInt(value *int) *int {
	if value == nil {
		return nil
	}
	copyValue := *value
	return &copyValue
}

func clonePeriodos(periodos []PeriodoParaCalculo) []PeriodoParaCalculo {
	resultado := make([]PeriodoParaCalculo, len(periodos))
	for i, periodo := range periodos {
		resultado[i] = periodo
		resultado[i].Media = cloneInt(periodo.Media)
		resultado[i].Recuperacao = cloneInt(periodo.Recuperacao)
		resultado[i].Notas = append([]model.NotaPonderada(nil), periodo.Notas...)
	}
	return resultado
}
