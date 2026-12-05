package model

import (
	"time"

	"github.com/google/uuid"
)

type StatusPolitica string

const (
	StatusPoliticaRascunho  StatusPolitica = "RASCUNHO"
	StatusPoliticaAtiva     StatusPolitica = "ATIVA"
	StatusPoliticaArquivada StatusPolitica = "ARQUIVADA"
)

type EscopoRecuperacao string

const (
	RecuperacaoPorPeriodo EscopoRecuperacao = "PERIODO"
	RecuperacaoAnual      EscopoRecuperacao = "ANUAL"
)

type MetodoMediaAnual string

const (
	MediaDosPeriodos         MetodoMediaAnual = "MEDIA_PERIODOS"
	MediaPonderadaAvaliacoes MetodoMediaAnual = "PESO_AVALIACOES"
)

type FormulaRecuperacao string

const (
	RecuperacaoMaiorNota FormulaRecuperacao = "MAIOR_NOTA"
	RecuperacaoMedia     FormulaRecuperacao = "MEDIA_ARITMETICA"
	RecuperacaoSubstitui FormulaRecuperacao = "SUBSTITUI_NOTA"
)

type PoliticaAvaliacao struct {
	ID                     uuid.UUID          `json:"id" db:"id"`
	InstituicaoID          uuid.UUID          `json:"instituicao_id" db:"instituicao_id"`
	InstituicaoNome        string             `json:"instituicao_nome,omitempty" db:"instituicao_nome"`
	AnoLetivo              int                `json:"ano_letivo" db:"ano_letivo"`
	Versao                 int                `json:"versao" db:"versao"`
	MediaAprovacao         *int               `json:"media_aprovacao,omitempty" db:"media_aprovacao"`
	FrequenciaMinima       *int               `json:"frequencia_minima,omitempty" db:"frequencia_minima"`
	MediaMinimaRecuperacao *int               `json:"media_minima_recuperacao,omitempty" db:"media_minima_recuperacao"`
	EscopoRecuperacao      EscopoRecuperacao  `json:"escopo_recuperacao,omitempty" db:"escopo_recuperacao"`
	MetodoMediaAnual       MetodoMediaAnual   `json:"metodo_media_anual,omitempty" db:"metodo_media_anual"`
	FormulaRecuperacao     FormulaRecuperacao `json:"formula_recuperacao,omitempty" db:"formula_recuperacao"`
	Status                 StatusPolitica     `json:"status" db:"status"`
	CriadoPor              uuid.UUID          `json:"criado_por" db:"criado_por"`
	CriadoEm               time.Time          `json:"criado_em" db:"criado_em"`
}

type FechamentoLetivo struct {
	InstituicaoID uuid.UUID `json:"instituicao_id" db:"instituicao_id"`
	AnoLetivo     int       `json:"ano_letivo" db:"ano_letivo"`
	PoliticaID    uuid.UUID `json:"politica_id" db:"politica_id"`
	FechadoPor    uuid.UUID `json:"fechado_por" db:"fechado_por"`
	FechadoEm     time.Time `json:"fechado_em" db:"fechado_em"`
}

type NotaRecuperacao struct {
	ID              uuid.UUID  `json:"id" db:"id"`
	InstituicaoID   uuid.UUID  `json:"instituicao_id" db:"instituicao_id"`
	AnoLetivo       int        `json:"ano_letivo" db:"ano_letivo"`
	TurmaID         uuid.UUID  `json:"turma_id" db:"turma_id"`
	AlunoID         uuid.UUID  `json:"aluno_id" db:"aluno_id"`
	DisciplinaID    uuid.UUID  `json:"disciplina_id" db:"disciplina_id"`
	PeriodoLetivoID *uuid.UUID `json:"periodo_letivo_id,omitempty" db:"periodo_letivo_id"`
	Valor           int        `json:"valor" db:"valor"`
	Observacao      string     `json:"observacao" db:"observacao"`
	LancadoPor      uuid.UUID  `json:"lancado_por" db:"lancado_por"`
	LancadoEm       time.Time  `json:"lancado_em" db:"lancado_em"`
	AtualizadoEm    time.Time  `json:"atualizado_em" db:"atualizado_em"`
}

type ResultadoAcademico struct {
	ID                   uuid.UUID       `json:"id" db:"id"`
	PoliticaID           uuid.UUID       `json:"politica_id" db:"politica_id"`
	TurmaID              uuid.UUID       `json:"turma_id" db:"turma_id"`
	AlunoID              uuid.UUID       `json:"aluno_id" db:"aluno_id"`
	DisciplinaID         uuid.UUID       `json:"disciplina_id" db:"disciplina_id"`
	AnoLetivo            int             `json:"ano_letivo" db:"ano_letivo"`
	MediaRegular         *int            `json:"media_regular,omitempty" db:"media_regular"`
	FrequenciaPercentual *int            `json:"frequencia_percentual,omitempty" db:"frequencia_percentual"`
	NotaRecuperacao      *int            `json:"nota_recuperacao,omitempty" db:"nota_recuperacao"`
	MediaFinal           *int            `json:"media_final,omitempty" db:"media_final"`
	Status               StatusAvaliacao `json:"status" db:"status"`
	CalculadoEm          time.Time       `json:"calculado_em" db:"calculado_em"`
}
