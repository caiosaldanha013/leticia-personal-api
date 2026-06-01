package models

import "encoding/json"

type Aluno struct {
	CPF               string  `json:"cpf"`
	Nome              string  `json:"nome"`
	RG                string  `json:"rg"`
	DataNascimento    string  `json:"data_nascimento"`
	Genero            string  `json:"genero"`
	EstadoCivil       string  `json:"estado_civil"`
	Email             string  `json:"email"`
	Celular           string  `json:"celular"`
	Endereco          string  `json:"endereco"`
	ContatoEmergencia string  `json:"contato_emergencia"`
	TelEmergencia     string  `json:"tel_emergencia"`
	PesoInicial       float64 `json:"peso_inicial"`
	AlturaInicial     float64 `json:"altura_inicial"`
	Restricoes        string  `json:"restricoes"`
	Plano             string  `json:"plano"`
	DataInicio        string  `json:"data_inicio"`
	Objetivo          string  `json:"objetivo"`
	Status            string  `json:"status"`
}

type Exercicio struct {
	ID                  int64  `json:"id"`
	Nome                string `json:"nome"`
	GrupoMuscular       string `json:"grupo_muscular"`
	MusculosTrabalhados string `json:"musculos_trabalhados"`
	TipoExercicio       string `json:"tipo_exercicio"`
	Equipamento         string `json:"equipamento"`
	Instrucoes          string `json:"instrucoes"`
	NivelDificuldade    string `json:"nivel_dificuldade"`
	ImagemPath          string `json:"imagem_path"`
}

type Avaliacao struct {
	ID                   int64           `json:"id"`
	CPF                  string          `json:"cpf"`
	AlunoNome            string          `json:"aluno_nome"`
	DataAvaliacao        string          `json:"data_avaliacao"`
	Peso                 float64         `json:"peso"`
	Altura               float64         `json:"altura"`
	MassaGordaPercentual float64         `json:"massa_gorda_percentual"`
	MassaMagraPercentual float64         `json:"massa_magra_percentual"`
	TaxaMetabolica       float64         `json:"taxa_metabolica"`
	IdadeCorporal        int64           `json:"idade_corporal"`
	Anamnese             json.RawMessage `json:"anamnese"`
	PARQ                 json.RawMessage `json:"parq"`
	Medidas              json.RawMessage `json:"medidas"`
	FotosPath            json.RawMessage `json:"fotos_path"`
}

type AgendaItem struct {
	ID          int64  `json:"id"`
	CPFAluno    string `json:"cpf_aluno"`
	NomeAluno   string `json:"nome_aluno"`
	DataAgenda  string `json:"data_agenda"`
	HoraInicio  string `json:"hora_inicio"`
	HoraFim     string `json:"hora_fim"`
	Tipo        string `json:"tipo"`
	Status      string `json:"status"`
	Observacoes string `json:"observacoes"`
}

type Pagamento struct {
	ID            int64   `json:"id"`
	CPF           string  `json:"cpf"`
	AlunoNome     string  `json:"aluno_nome"`
	DataPagamento string  `json:"data_pagamento"`
	Valor         float64 `json:"valor"`
	Plano         string  `json:"plano"`
	MesReferencia string  `json:"mes_referencia"`
	Status        string  `json:"status"`
	Metodo        string  `json:"metodo"`
	Observacoes   string  `json:"observacoes"`
}

type FinanceiroStatus struct {
	Nome             string `json:"nome"`
	CPF              string `json:"cpf"`
	Plano            string `json:"plano"`
	Celular          string `json:"celular"`
	UltimoMes        string `json:"ultimo_mes"`
	DataUltimo       string `json:"data_ultimo"`
	Vencimento       string `json:"vencimento"`
	StatusFinanceiro string `json:"status_financeiro"`
	DiasAtraso       int    `json:"dias_atraso"`
}

type Produto struct {
	ID        int64   `json:"id"`
	Nome      string  `json:"nome"`
	Preco     float64 `json:"preco"`
	Estoque   int64   `json:"estoque"`
	Categoria string  `json:"categoria"`
}

type VendaItem struct {
	ID        int64   `json:"id"`
	Nome      string  `json:"nome"`
	PrecoUnit float64 `json:"preco_unit"`
	Qtd       int64   `json:"qtd"`
	Subtotal  float64 `json:"subtotal"`
}

type Venda struct {
	ID              int64           `json:"id"`
	DataVenda       string          `json:"data_venda"`
	CPFAluno        string          `json:"cpf_aluno"`
	NomeAluno       string          `json:"nome_aluno"`
	Itens           json.RawMessage `json:"itens_json"`
	ValorTotal      float64         `json:"valor_total"`
	MetodoPagamento string          `json:"metodo_pagamento"`
}

type VendaInput struct {
	DataVenda       string      `json:"data_venda"`
	CPFAluno        string      `json:"cpf_aluno"`
	NomeAluno       string      `json:"nome_aluno"`
	Itens           []VendaItem `json:"itens"`
	ValorTotal      float64     `json:"valor_total"`
	MetodoPagamento string      `json:"metodo_pagamento"`
}

type FichaTreino struct {
	ID          int64           `json:"id"`
	CPFAluno    string          `json:"cpf_aluno"`
	NomeAluno   string          `json:"nome_aluno"`
	DataCriacao string          `json:"data_criacao"`
	Titulo      string          `json:"titulo"`
	Exercicios  json.RawMessage `json:"exercicios_json"`
	Observacoes string          `json:"observacoes"`
}

type FichaExercicio struct {
	Exercicio
	Series string `json:"series"`
	Reps   string `json:"reps"`
	Carga  string `json:"carga"`
	Obs    string `json:"obs"`
}

type FichaCompleta struct {
	FichaTreino
	ExerciciosCompletos []FichaExercicio `json:"exercicios_completos"`
}
