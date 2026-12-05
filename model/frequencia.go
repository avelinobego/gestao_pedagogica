package model

import (
	"time"

	"github.com/google/uuid"
)

type SituacaoFrequencia string

const (
	FrequenciaPresente           SituacaoFrequencia = "PRESENTE"
	FrequenciaAusente            SituacaoFrequencia = "AUSENTE"
	FrequenciaAusenteJustificada SituacaoFrequencia = "AUSENTE_JUSTIFICADA"
)

type Frequencia struct {
	ID              uuid.UUID          `json:"id" db:"id"`
	TurmaID         uuid.UUID          `json:"turma_id" db:"turma_id"`
	TurmaNome       string             `json:"turma_nome,omitempty" db:"turma_nome"`
	PeriodoLetivoID uuid.UUID          `json:"periodo_letivo_id" db:"periodo_letivo_id"`
	PeriodoNome     string             `json:"periodo_nome,omitempty" db:"periodo_nome"`
	AlunoID         uuid.UUID          `json:"aluno_id" db:"aluno_id"`
	AlunoNome       string             `json:"aluno_nome,omitempty" db:"aluno_nome"`
	DataAula        time.Time          `json:"data_aula" db:"data_aula"`
	NumeroAula      int                `json:"numero_aula" db:"numero_aula"`
	Situacao        SituacaoFrequencia `json:"situacao" db:"situacao"`
	Observacao      string             `json:"observacao" db:"observacao"`
	LancadoPor      uuid.UUID          `json:"lancado_por" db:"lancado_por"`
	LancadoEm       time.Time          `json:"lancado_em" db:"lancado_em"`
	AtualizadoEm    time.Time          `json:"atualizado_em" db:"atualizado_em"`
}

type AlunoChamada struct {
	AlunoID    uuid.UUID          `json:"aluno_id" db:"aluno_id"`
	AlunoNome  string             `json:"aluno_nome" db:"aluno_nome"`
	Situacao   SituacaoFrequencia `json:"situacao" db:"situacao"`
	Observacao string             `json:"observacao" db:"observacao"`
}

type ResumoChamada struct {
	TurmaID         uuid.UUID `json:"turma_id" db:"turma_id"`
	TurmaNome       string    `json:"turma_nome" db:"turma_nome"`
	PeriodoLetivoID uuid.UUID `json:"periodo_letivo_id" db:"periodo_letivo_id"`
	PeriodoNome     string    `json:"periodo_nome" db:"periodo_nome"`
	DataAula        time.Time `json:"data_aula" db:"data_aula"`
	NumeroAula      int       `json:"numero_aula" db:"numero_aula"`
	TotalAlunos     int       `json:"total_alunos" db:"total_alunos"`
	TotalAusencias  int       `json:"total_ausencias" db:"total_ausencias"`
}
