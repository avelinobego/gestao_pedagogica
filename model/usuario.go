package model

import (
	"time"

	"github.com/google/uuid"
)

type PapelUsuario string

const (
	PapelAdmin     PapelUsuario = "ADMIN"
	PapelProfessor PapelUsuario = "PROFESSOR"
)

type Usuario struct {
	ID       uuid.UUID    `json:"id" db:"id"`
	Nome     string       `json:"nome" db:"nome"`
	Email    string       `json:"email" db:"email"`
	Papel    PapelUsuario `json:"papel" db:"papel"`
	Ativo    bool         `json:"ativo" db:"ativo"`
	CriadoEm time.Time    `json:"criado_em" db:"criado_em"`
}
