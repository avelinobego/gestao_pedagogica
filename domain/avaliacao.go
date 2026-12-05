package domain

import (
	"errors"
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/avelinobego/gestao_pedagogica/model"
	"github.com/google/uuid"
)

const NotaMaximaEscala = 1000

var ErrSemAvaliacoes = errors.New("não há notas para calcular a média")

func ValidarAvaliacao(avaliacao model.Avaliacao) error {
	if avaliacao.TurmaID == uuid.Nil || avaliacao.DisciplinaID == uuid.Nil || avaliacao.PeriodoLetivoID == uuid.Nil {
		return errors.New("turma, disciplina e período letivo da avaliação são obrigatórios")
	}
	if err := validarTexto("título da avaliação", avaliacao.Titulo, 255); err != nil {
		return err
	}
	if utf8.RuneCountInString(avaliacao.Descricao) > 5000 {
		return errors.New("descrição da avaliação deve ter até 5.000 caracteres")
	}
	if avaliacao.Peso <= 0 {
		return errors.New("peso da avaliação deve ser maior que zero")
	}
	if avaliacao.NotaMaxima <= 0 || avaliacao.NotaMaxima > NotaMaximaEscala {
		return fmt.Errorf("nota máxima deve estar entre 0,01 e 10,00")
	}
	if avaliacao.DataAplicacao.IsZero() {
		return errors.New("data de aplicação da avaliação é obrigatória")
	}
	switch avaliacao.Tipo {
	case model.TipoProva, model.TipoTrabalho, model.TipoAtividade, model.TipoExameFinal:
	default:
		return errors.New("tipo de avaliação inválido")
	}
	return nil
}

func ValidarNota(avaliacao model.Avaliacao, valor int) error {
	if err := ValidarAvaliacao(avaliacao); err != nil {
		return fmt.Errorf("avaliação inválida: %w", err)
	}
	if valor < 0 || valor > avaliacao.NotaMaxima {
		return fmt.Errorf("nota deve estar entre 0,00 e %s", formatarNota(avaliacao.NotaMaxima))
	}
	return nil
}

func ValidarPeriodoLetivo(periodo model.PeriodoLetivo) error {
	if err := validarTexto("nome do período letivo", periodo.Nome, 100); err != nil {
		return err
	}
	if periodo.AnoLetivo < 2000 {
		return errors.New("ano letivo deve ser igual ou posterior a 2000")
	}
	if periodo.Ordem <= 0 {
		return errors.New("ordem do período letivo deve ser maior que zero")
	}
	if periodo.DataInicio.IsZero() || periodo.DataFim.IsZero() {
		return errors.New("datas de início e fim do período letivo são obrigatórias")
	}
	if dataLetiva(periodo.DataFim).Before(dataLetiva(periodo.DataInicio)) {
		return errors.New("data final do período letivo não pode preceder a data inicial")
	}
	return nil
}

func CalcularMediaPonderada(notas []model.NotaPonderada) (int, error) {
	if len(notas) == 0 {
		return 0, ErrSemAvaliacoes
	}
	var somaPonderada int64
	var somaPesos int64
	for _, nota := range notas {
		if nota.Peso <= 0 {
			return 0, errors.New("peso da nota deve ser maior que zero")
		}
		if nota.Valor < 0 || nota.Valor > NotaMaximaEscala {
			return 0, errors.New("nota fora da escala de 0,00 a 10,00")
		}
		somaPonderada += int64(nota.Valor) * int64(nota.Peso)
		somaPesos += int64(nota.Peso)
	}
	media := (somaPonderada + somaPesos/2) / somaPesos
	return int(media), nil
}

func formatarNota(valor int) string {
	inteiro := valor / 100
	decimal := valor % 100
	return fmt.Sprintf("%d,%02d", inteiro, decimal)
}

func dataLetiva(valor time.Time) time.Time {
	return time.Date(valor.Year(), valor.Month(), valor.Day(), 0, 0, 0, 0, valor.Location())
}
