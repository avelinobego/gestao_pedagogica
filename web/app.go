package web

import (
	"fmt"
	"net/http"
)

func NewHandler(
	matriculas MatriculaUseCases,
	academico AcademicoUseCases,
	avaliacoes AvaliacaoUseCases,
	frequencia FrequenciaUseCases,
	boletins BoletimUseCases,
	auth AuthUseCases,
	cookieSecure bool,
) (http.Handler, error) {
	matriculasHandler, err := NewMatriculasHandler(matriculas)
	if err != nil {
		return nil, err
	}
	authHandler, err := NewAutenticacaoHandler(auth, cookieSecure)
	if err != nil {
		return nil, fmt.Errorf("falha ao configurar autenticação: %w", err)
	}
	avaliacoesHandler, err := NewAvaliacoesHandler(avaliacoes)
	if err != nil {
		return nil, fmt.Errorf("falha ao configurar avaliações: %w", err)
	}
	frequenciaHandler, err := NewFrequenciaHandler(frequencia)
	if err != nil {
		return nil, fmt.Errorf("falha ao configurar frequência: %w", err)
	}
	boletimHandler, err := NewBoletimHandler(boletins)
	if err != nil {
		return nil, fmt.Errorf("falha ao configurar boletins: %w", err)
	}
	politicaHandler, err := NewPoliticaAvaliacaoHandler(PoliticaAvaliacaoService{})
	if err != nil {
		return nil, fmt.Errorf("falha ao configurar políticas de avaliação: %w", err)
	}
	academicoHandler, err := NewAcademicoHandler(academico)
	if err != nil {
		return nil, fmt.Errorf("falha ao configurar módulo acadêmico: %w", err)
	}
	alunosHandler, err := NewAlunosHandler(AlunoService{})
	if err != nil {
		return nil, fmt.Errorf("falha ao configurar módulo de alunos: %w", err)
	}

	mux := http.NewServeMux()
	mux.Handle("/academico", academicoHandler)
	mux.Handle("/academico/", academicoHandler)
	mux.Handle("/alunos", alunosHandler)
	mux.Handle("/alunos/", alunosHandler)
	mux.Handle("GET /alunos/{id}/matriculas", matriculasHandler)
	mux.Handle("/responsaveis", alunosHandler)
	mux.Handle("/responsaveis/", alunosHandler)
	mux.Handle("/avaliacoes", avaliacoesHandler)
	mux.Handle("/avaliacoes/", avaliacoesHandler)
	mux.Handle("/periodos/", avaliacoesHandler)
	mux.Handle("/frequencia", frequenciaHandler)
	mux.Handle("/frequencia/", frequenciaHandler)
	mux.Handle("/boletins", boletimHandler)
	mux.Handle("/boletins/", boletimHandler)
	mux.Handle("/politicas-avaliacao", politicaHandler)
	mux.Handle("/politicas-avaliacao/", politicaHandler)
	mux.Handle("/recuperacoes", politicaHandler)
	mux.Handle("/recuperacoes/", politicaHandler)
	mux.Handle("/", matriculasHandler)
	return authHandler.Handler(mux), nil
}
