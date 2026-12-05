package domain

import (
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"unicode/utf8"

	"github.com/avelinobego/gestao_pedagogica/model"
)

func ValidarUsuario(usuario model.Usuario, senha string) error {
	if err := validarTexto("nome do usuário", usuario.Nome, 150); err != nil {
		return err
	}
	if len(usuario.Email) > 254 {
		return errors.New("e-mail do usuário deve ter até 254 caracteres")
	}
	endereco, err := mail.ParseAddress(usuario.Email)
	if err != nil || endereco.Address != usuario.Email {
		return errors.New("e-mail do usuário inválido")
	}
	if usuario.Papel != model.PapelProfessor && usuario.Papel != model.PapelAdmin {
		return errors.New("papel de usuário inválido")
	}
	if utf8.RuneCountInString(senha) < 12 || len(senha) > 72 {
		return errors.New("a senha deve ter ao menos 12 caracteres e no máximo 72 bytes")
	}
	if strings.TrimSpace(senha) != senha {
		return fmt.Errorf("a senha não pode começar ou terminar com espaços")
	}
	return nil
}
