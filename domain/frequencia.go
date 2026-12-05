package domain

import (
	"errors"
	"fmt"
	"unicode/utf8"

	"github.com/avelinobego/gestao_pedagogica/model"
	"github.com/google/uuid"
)

func ValidarAlunoChamada(aluno model.AlunoChamada) error {
	if aluno.AlunoID == uuid.Nil {
		return errors.New("identificador do aluno é obrigatório")
	}
	switch aluno.Situacao {
	case model.FrequenciaPresente, model.FrequenciaAusente, model.FrequenciaAusenteJustificada:
	default:
		return errors.New("situação de frequência inválida")
	}
	if utf8.RuneCountInString(aluno.Observacao) > 2000 {
		return fmt.Errorf("observação de frequência deve ter até 2.000 caracteres")
	}
	if aluno.Situacao == model.FrequenciaAusenteJustificada && aluno.Observacao == "" {
		return errors.New("informe a justificativa da ausência")
	}
	return nil
}
