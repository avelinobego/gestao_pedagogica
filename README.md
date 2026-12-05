# Gestão Pedagógica

Projeto em Go para gestão pedagógica, com estruturas acadêmicas, avaliação e matrícula. O código está organizado em um único módulo Go:

```text
github.com/avelinobego/gestao_pedagogica
```

> **Escopo atual:** páginas HTML server-rendered para gestão acadêmica, avaliações/notas, frequência por aula e boletins. O acesso exige autenticação; existem os perfis de administrador e professor. Critérios de aprovação e recuperação são configurados por instituição e ano letivo; não há valores presumidos.

## Requisitos

- Go na versão indicada em [`go.mod`](./go.mod) (`1.27.1`).
- PostgreSQL para executar as operações de persistência.
- Docker (ou runtime compatível com a API Docker) para executar os testes de integração.

## Organização do código

| Diretório | Responsabilidade |
| --- | --- |
| `cmd/` | Inicialização e encerramento do servidor HTTP. |
| `model/` | Estruturas de dados e tipos de status do sistema. |
| `domain/` | Regras de negócio independentes de persistência, incluindo cálculos e especificações de avaliação. |
| `service/` | Operações de leitura e persistência dos contextos implementados. |
| `web/` | Handlers HTTP, rotas e templates HTML. |
| `shared/` | Configuração e infraestrutura compartilhada. |
| `shared/plataforma/` | Acesso ao banco, composição de handlers transacionais e migrations SQL. |

## Configuração do banco

A configuração usa Viper com o nome `gestao`. O código adiciona `$HOME/.config` e `.` aos diretórios de busca. Como `$HOME` é passado literalmente ao Viper e não é expandido pelo shell, use `gestao.yaml` no diretório de execução para a busca funcionar como esperado. Exemplo:

```yaml
database:
  driver: postgres
  dsn: "host=localhost port=5432 user=postgres password=SUA_SENHA dbname=gestao_pedagogica sslmode=disable"
```

Substitua usuário, senha e demais parâmetros pelos valores do seu ambiente. Não versione credenciais reais.
Os valores `DATABASE_DRIVER` e `DATABASE_DSN`, quando definidos no ambiente, substituem os campos correspondentes do arquivo.

O endereço HTTP pode ser configurado no mesmo arquivo:

```yaml
server:
  address: "127.0.0.1:8080"
  cookie_secure: false
```

O servidor carrega a configuração e conecta ao banco durante a inicialização. A conexão é fechada ao encerrar o processo. O driver PostgreSQL (`lib/pq`) é registrado pela camada de infraestrutura. `COOKIE_SECURE=true` também pode ser definido no ambiente; essa opção ativa o atributo `Secure` dos cookies e HSTS. Sem ela, o servidor recusa endereços de escuta que não sejam loopback.

O primeiro administrador é criado somente quando ainda não existe nenhum. Configure `BOOTSTRAP_ADMIN_EMAIL` e `BOOTSTRAP_ADMIN_PASSWORD` no ambiente antes da primeira inicialização. A senha deve ter ao menos 12 caracteres e no máximo 72 bytes. Não há credenciais padrão; depois do bootstrap, essas variáveis não alteram a conta existente.

## Banco de dados e migrations

Os arquivos SQL estão em `shared/plataforma/migrations/`. Há migrations `up` para criar e popular as tabelas e migrations `down` correspondentes para revertê-las. A migration inicial habilita a extensão PostgreSQL `uuid-ossp`. Aplique todos os arquivos `up` em ordem numérica (`000001` a `000009`), usando a ferramenta de banco de dados adotada no seu ambiente. O repositório não inclui um executor automático de migrations; confirme que o banco e as extensões exigidas pelos scripts estão preparados antes de aplicá-los. A suíte de integração cria um PostgreSQL efêmero, aplica as migrations e testa a reversão/reaplicação das migrations acadêmicas; veja `make test-db`.

### Acesso e perfis

Após o bootstrap, entre em `/login`. Administradores podem cadastrar professores em `/usuarios/novo`, atribuindo ao menos uma turma. Administradores têm acesso global aos dados das instituições; professores só podem consultar e alterar avaliações, frequências e boletins das turmas atribuídas. As áreas de alunos, responsáveis, matrículas e cadastros acadêmicos são administrativas.

As senhas são armazenadas com bcrypt. As sessões expiram após oito horas, usam tokens aleatórios armazenados no banco somente como hash e são enviadas em cookie `HttpOnly`, `SameSite=Strict`; `COOKIE_SECURE=true` acrescenta `Secure`. O logout é feito por `POST /logout`. Requisições de alteração têm proteção contra cross-origin.

Para implantação atrás de proxy TLS, configure `COOKIE_SECURE=true`, faça o proxy terminar TLS e restrinja o acesso direto à porta da aplicação. Essa opção protege o cookie, mas não configura TLS no próprio servidor Go. Não exponha a aplicação sem HTTPS e controles de rede adequados.

O login ainda não limita a frequência de tentativas. Antes de disponibilizar a aplicação publicamente, implemente limitação de tentativas e monitore falhas de autenticação.

## Executar

Depois de configurar o PostgreSQL e aplicar as migrations:

Na raiz do repositório:

```sh
go run ./cmd
```

O endereço de escuta vem de `server.address` em `gestao.yaml`; se omitido, usa `127.0.0.1:8080`. A variável de ambiente `HTTP_ADDR`, quando definida, sobrescreve o valor do arquivo. O servidor fica acessível localmente em <http://127.0.0.1:8080/>. Por exemplo:

```sh
HTTP_ADDR=127.0.0.1:8080 go run ./cmd
```

O `Makefile` também define o alvo `run`:

```sh
make run
```

### Rotas

| Método | Rota | Ação |
| --- | --- | --- |
| `GET` | `/` | Exibe a página inicial com atalhos para matrículas. |
| `GET` | `/alunos` | Lista alunos e permite iniciar o cadastro. |
| `GET` | `/alunos/novo` | Exibe o formulário de aluno. |
| `POST` | `/alunos` | Valida e cria um aluno. |
| `GET` | `/alunos/{id}` | Exibe aluno e seus vínculos com responsáveis. |
| `GET` | `/alunos/{id}/editar` | Exibe o formulário de edição do aluno. |
| `POST` | `/alunos/{id}` | Atualiza os dados do aluno sem alterar seu status. |
| `POST` | `/alunos/{id}/inativar` | Inativa aluno sem matrículas ativas. |
| `POST` | `/alunos/{id}/responsaveis` | Vincula responsável existente ao aluno. |
| `POST` | `/alunos/{id}/responsaveis/{responsavel_id}` | Atualiza parentesco e indicação de responsável principal. |
| `POST` | `/alunos/{id}/responsaveis/{responsavel_id}/excluir` | Remove vínculo aluno-responsável. |
| `GET` | `/responsaveis` | Lista responsáveis cadastrados. |
| `GET` | `/responsaveis/novo` | Exibe formulário de responsável. |
| `POST` | `/responsaveis` | Cria responsável. |
| `GET` | `/responsaveis/{id}/editar` | Exibe formulário de edição do responsável. |
| `POST` | `/responsaveis/{id}` | Atualiza responsável. |
| `POST` | `/responsaveis/{id}/excluir` | Exclui responsável somente quando não há vínculos. |
| `GET` | `/matriculas` | Lista matrículas cadastradas. |
| `GET` | `/matriculas/nova` | Exibe o formulário de cadastro. |
| `POST` | `/matriculas` | Valida e cria uma matrícula. |
| `GET` | `/matriculas/{id}` | Exibe matrícula e ações compatíveis com o status. |
| `GET` | `/matriculas/{id}/editar` | Exibe formulário para alterar número, data e observação. |
| `POST` | `/matriculas/{id}` | Atualiza dados sem alterar status nem aluno/turma. |
| `GET` | `/alunos/{id}/matriculas` | Lista o histórico de matrículas do aluno. |
| `POST` | `/matriculas/{id}/cancelar` | Cancela uma matrícula. |
| `POST` | `/matriculas/{id}/trancar` | Tranca matrícula ativa. |
| `POST` | `/matriculas/{id}/concluir` | Conclui matrícula ativa e registra data de conclusão. |
| `POST` | `/matriculas/{id}/ativar` | Reativa uma matrícula cancelada ou trancada. |
| `GET` | `/academico` | Exibe a página inicial do módulo acadêmico. |
| `GET` | `/academico/{entidade}` | Lista instituições, cursos, etapas, disciplinas ou turmas. |
| `GET` | `/academico/{entidade}/nova` | Exibe o formulário para novo cadastro. |
| `POST` | `/academico/{entidade}` | Valida e cria um cadastro acadêmico. |
| `GET` | `/academico/{entidade}/{id}/editar` | Exibe o formulário de edição. |
| `POST` | `/academico/{entidade}/{id}` | Atualiza um cadastro acadêmico. |
| `POST` | `/academico/instituicoes/{id}/inativar` | Inativa uma instituição sem apagar o histórico. |
| `POST` | `/academico/cursos/{id}/inativar` | Inativa um curso sem apagar o histórico. |
| `POST` | `/academico/etapas/{id}/excluir` | Exclui uma etapa somente quando não houver turmas vinculadas. |
| `POST` | `/academico/disciplinas/{id}/inativar` | Inativa uma disciplina sem apagar o histórico. |
| `POST` | `/academico/turmas/{id}/encerrar` | Encerra uma turma sem apagar o histórico. |
| `GET` | `/login` | Exibe o formulário de autenticação. |
| `POST` | `/login` | Autentica e inicia uma sessão. |
| `POST` | `/logout` | Revoga a sessão atual. |
| `GET` | `/usuarios` | Lista os usuários ativos (administrador). |
| `GET` | `/usuarios/novo` | Exibe o formulário de cadastro de professor (administrador). |
| `POST` | `/usuarios/novo` | Cria professor e atribui turmas (administrador). |
| `GET` | `/avaliacoes` | Lista avaliações acessíveis ao usuário. |
| `GET` | `/avaliacoes/nova` | Exibe formulário de avaliação. |
| `POST` | `/avaliacoes` | Cria avaliação. |
| `GET` | `/avaliacoes/{id}` | Exibe avaliação, alunos e notas. |
| `POST` | `/avaliacoes/{id}/notas` | Registra ou atualiza notas dos alunos. |
| `GET` | `/periodos/novo` | Exibe formulário de período letivo (administrador). |
| `POST` | `/periodos` | Cria período letivo (administrador). |
| `GET` | `/frequencia` | Lista chamadas e resumos acessíveis ao usuário. |
| `GET` | `/frequencia/nova` | Exibe chamada; aceita `turma_id`, `periodo_letivo_id`, `data_aula` e `numero_aula` na query. |
| `POST` | `/frequencia` | Registra chamada completa da turma. |
| `GET` | `/boletins` | Lista turmas para consulta de boletins. |
| `GET` | `/boletins/turmas/{id}` | Exibe médias por período e ausências dos alunos da turma. |
| `GET` | `/politicas-avaliacao` | Lista políticas versionadas por instituição e ano (administrador). |
| `GET` | `/politicas-avaliacao/nova` | Exibe o formulário para um rascunho de política (administrador). |
| `POST` | `/politicas-avaliacao` | Persiste uma nova versão de política (administrador). |
| `POST` | `/politicas-avaliacao/{id}/ativar` | Valida e ativa uma versão completa (administrador). |
| `POST` | `/politicas-avaliacao/fechar` | Fecha o ano letivo e calcula os resultados (administrador). |
| `GET` | `/recuperacoes/nova` | Exibe formulário de lançamento de recuperação (administrador). |
| `POST` | `/recuperacoes` | Registra ou atualiza a nota de recuperação e recalcula o resultado (administrador). |
| `GET` | `/healthz` | Verifica conectividade com o banco, sem exigir sessão. |

Os valores de `{entidade}` são `instituicoes`, `cursos`, `etapas`, `disciplinas` e `turmas`. Para criar uma matrícula, o aluno e a turma devem estar ativos e pertencer à mesma instituição; o mesmo aluno não pode ser matriculado duas vezes na mesma turma, e o número da matrícula deve ser único dentro da turma. Matrículas ativas podem ser canceladas, trancadas ou concluídas; matrículas canceladas e trancadas podem ser reativadas; matrículas concluídas são terminais. A inativação do aluno é bloqueada enquanto houver matrícula ativa, e responsáveis com vínculos devem ser desvinculados antes da exclusão. Instituições, cursos e disciplinas são inativados, turmas são encerradas, e etapas só podem ser excluídas se não houver turmas vinculadas.

Notas são informadas na escala de 0,00 a 10,00, com duas casas decimais; o banco as armazena em centésimos. Frequência é armazenada em pontos-base (por exemplo, `8.500` representa `85,00%`). A média por período é ponderada pelos pesos das avaliações. A chamada exige uma situação para cada aluno; falta justificada exige observação e continua contabilizada como ausência.

Administradores criam rascunhos em `/politicas-avaliacao`, definindo média mínima, frequência mínima, média mínima para recuperação, escopo anual ou por período, método da média anual e fórmula de recuperação. Os critérios não têm valores padrão: a ativação valida os campos obrigatórios e rejeita políticas incompletas. Cada alteração de critérios é uma nova versão, preservando as versões anteriores. A recuperação pode substituir a nota, calcular média aritmética ou manter a maior nota.

Uma política ativa não publica resultados por si só. O administrador fecha explicitamente o ano letivo para calcular aprovação, reprovação e recuperação. Para evitar resultado final baseado em dados parciais, cada período letivo cadastrado no ano precisa ter avaliações e todas as notas do aluno; também é necessário haver registros de frequência. Sem política ativa, fechamento ou dados completos, o boletim indica “Em andamento”. Alterações posteriores em notas ou frequência recalculam os resultados e criam snapshots com a versão da política utilizada; lançamentos de recuperação também recalculam o boletim.

## Validar

Compilar todos os pacotes:

```sh
go build ./...
```

Executar o analisador estático:

```sh
go vet ./...
```

Executar os testes de domínio, que não precisam de conexão com o banco:

```sh
go test ./domain
```

Os testes curtos de domínio e os testes de `web` usam dependências simuladas e não precisam do PostgreSQL:

```sh
go test ./web
```

Os testes de integração de `service` e de conexão usam Testcontainers-Go para criar um PostgreSQL efêmero, aplicar todas as migrations `up` e removê-lo ao fim da suíte. É necessário ter Docker (ou um runtime compatível com a API Docker) disponível; esses testes não usam o banco configurado para a aplicação e falham explicitamente se o container não puder ser iniciado.

Execute somente as suítes com integração de banco usando:

```sh
make test-db
```

Ou execute os testes sem integrações de banco com `go test -short ./...`.
