package database

import (
	"database/sql"
	"net"
	"net/url"
	"os"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func Open() (*sql.DB, string, error) {
	dsn := resolveDSN()
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, "", err
	}
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)

	if err := db.Ping(); err != nil {
		db.Close()
		return nil, "", err
	}

	if err := migrate(db); err != nil {
		db.Close()
		return nil, "", err
	}

	return db, dsn, nil
}

func resolveDSN() string {
	if env := os.Getenv("DATABASE_URL"); env != "" {
		return env
	}

	host := getenv("PGHOST", "localhost")
	port := getenv("PGPORT", "15432")
	user := getenv("PGUSER", "postgres")
	password := getenv("PGPASSWORD", "postgres")
	dbname := getenv("PGDATABASE", "leticia_personal")
	sslMode := getenv("PGSSLMODE", "disable")

	dsn := url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(user, password),
		Host:   net.JoinHostPort(host, port),
		Path:   dbname,
	}
	query := dsn.Query()
	query.Set("sslmode", sslMode)
	dsn.RawQuery = query.Encode()
	return dsn.String()
}

func getenv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func migrate(db *sql.DB) error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS exercicios (
			id BIGSERIAL PRIMARY KEY,
			nome TEXT UNIQUE,
			grupo_muscular TEXT,
			musculos_trabalhados TEXT,
			tipo_exercicio TEXT,
			equipamento TEXT,
			instrucoes TEXT,
			nivel_dificuldade TEXT,
			imagem_path TEXT
		)`,
		`CREATE TABLE IF NOT EXISTS avaliacoes (
			id BIGSERIAL PRIMARY KEY,
			cpf TEXT,
			aluno_nome TEXT,
			data_avaliacao DATE,
			peso REAL,
			altura REAL,
			massa_gorda_percentual REAL,
			massa_magra_percentual REAL,
			taxa_metabolica REAL,
			idade_corporal BIGINT,
			anamnese JSONB DEFAULT '{}'::jsonb,
			parq JSONB DEFAULT '{}'::jsonb,
			medidas JSONB DEFAULT '{}'::jsonb,
			fotos_path JSONB DEFAULT '[]'::jsonb
		)`,
		`CREATE TABLE IF NOT EXISTS agenda (
			id BIGSERIAL PRIMARY KEY,
			cpf_aluno TEXT,
			nome_aluno TEXT,
			data_agenda DATE,
			hora_inicio TIME,
			hora_fim TIME,
			tipo TEXT,
			status TEXT,
			observacoes TEXT
		)`,
		`CREATE TABLE IF NOT EXISTS alunos (
			cpf TEXT PRIMARY KEY,
			nome TEXT,
			rg TEXT,
			data_nascimento DATE,
			genero TEXT,
			estado_civil TEXT,
			email TEXT,
			celular TEXT,
			endereco TEXT,
			contato_emergencia TEXT,
			tel_emergencia TEXT,
			peso_inicial REAL,
			altura_inicial REAL,
			restricoes TEXT,
			plano TEXT,
			data_inicio DATE,
			objetivo TEXT,
			status TEXT
		)`,
		`CREATE TABLE IF NOT EXISTS pagamentos (
			id BIGSERIAL PRIMARY KEY,
			cpf TEXT,
			aluno_nome TEXT,
			data_pagamento DATE,
			valor REAL,
			plano TEXT,
			mes_referencia TEXT,
			status TEXT,
			metodo TEXT,
			observacoes TEXT
		)`,
		`CREATE TABLE IF NOT EXISTS produtos (
			id BIGSERIAL PRIMARY KEY,
			nome TEXT,
			preco REAL,
			estoque BIGINT,
			categoria TEXT
		)`,
		`CREATE TABLE IF NOT EXISTS vendas (
			id BIGSERIAL PRIMARY KEY,
			data_venda DATE,
			cpf_aluno TEXT,
			nome_aluno TEXT,
			itens_json JSONB DEFAULT '[]'::jsonb,
			valor_total REAL,
			metodo_pagamento TEXT
		)`,
		`CREATE TABLE IF NOT EXISTS fichas_treino (
			id BIGSERIAL PRIMARY KEY,
			cpf_aluno TEXT,
			nome_aluno TEXT,
			data_criacao DATE,
			titulo TEXT,
			exercicios_json JSONB DEFAULT '[]'::jsonb,
			observacoes TEXT
		)`,
		`CREATE INDEX IF NOT EXISTS idx_alunos_nome ON alunos (nome)`,
		`CREATE INDEX IF NOT EXISTS idx_avaliacoes_cpf ON avaliacoes (cpf)`,
		`CREATE INDEX IF NOT EXISTS idx_agenda_data ON agenda (data_agenda, hora_inicio)`,
		`CREATE INDEX IF NOT EXISTS idx_agenda_cpf ON agenda (cpf_aluno)`,
		`CREATE INDEX IF NOT EXISTS idx_pagamentos_cpf ON pagamentos (cpf)`,
		`CREATE INDEX IF NOT EXISTS idx_fichas_cpf ON fichas_treino (cpf_aluno)`,
	}

	for _, statement := range statements {
		if _, err := db.Exec(statement); err != nil {
			return err
		}
	}

	return nil
}
