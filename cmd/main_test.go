package main

import "testing"

func TestValidarExposicaoCookie(t *testing.T) {
	testes := []struct {
		endereco     string
		cookieSecure bool
		esperaErro   bool
	}{
		{endereco: "127.0.0.1:8080"},
		{endereco: "localhost:8080"},
		{endereco: "0.0.0.0:8080", cookieSecure: true},
		{endereco: "0.0.0.0:8080", esperaErro: true},
		{endereco: ":8080", esperaErro: true},
		{endereco: "127.0.0.1", esperaErro: true},
	}
	for _, tt := range testes {
		t.Run(tt.endereco, func(t *testing.T) {
			err := validarExposicaoCookie(tt.endereco, tt.cookieSecure)
			if (err != nil) != tt.esperaErro {
				t.Fatalf("validarExposicaoCookie() erro = %v, esperaErro %v", err, tt.esperaErro)
			}
		})
	}
}
