package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"leticia-personal/backend/internal/models"
)

type Server struct {
	db  *sql.DB
	mux *http.ServeMux
}

type scanner interface {
	Scan(dest ...any) error
}

func NewServer(db *sql.DB) *Server {
	s := &Server{
		db:  db,
		mux: http.NewServeMux(),
	}
	s.routes()
	return s
}

func (s *Server) Handler() http.Handler {
	return cors(s.mux)
}

func (s *Server) routes() {
	s.mux.HandleFunc("/health", s.handleHealth)
	s.mux.HandleFunc("/media/", s.handleMedia)
	s.mux.HandleFunc("/api/uploads/", s.handleUpload)

	s.mux.HandleFunc("/api/alunos", s.handleAlunos)
	s.mux.HandleFunc("/api/alunos/", s.handleAlunoByCPF)

	s.mux.HandleFunc("/api/exercicios", s.handleExercicios)
	s.mux.HandleFunc("/api/exercicios/", s.handleExercicioByID)

	s.mux.HandleFunc("/api/avaliacoes", s.handleAvaliacoes)
	s.mux.HandleFunc("/api/avaliacoes/", s.handleAvaliacaoByID)

	s.mux.HandleFunc("/api/agenda", s.handleAgenda)
	s.mux.HandleFunc("/api/agenda/", s.handleAgendaByID)

	s.mux.HandleFunc("/api/pagamentos", s.handlePagamentos)
	s.mux.HandleFunc("/api/pagamentos/", s.handlePagamentoByID)
	s.mux.HandleFunc("/api/financeiro/status", s.handleFinanceiroStatus)

	s.mux.HandleFunc("/api/produtos", s.handleProdutos)
	s.mux.HandleFunc("/api/produtos/", s.handleProdutoByID)

	s.mux.HandleFunc("/api/vendas", s.handleVendas)

	s.mux.HandleFunc("/api/treinos/gerar/salvar", s.handleGerarTreinoSalvar)
	s.mux.HandleFunc("/api/treinos/gerar", s.handleGerarTreino)
	s.mux.HandleFunc("/api/fichas", s.handleFichas)
	s.mux.HandleFunc("/api/fichas/", s.handleFichaByID)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleAlunos(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		search := strings.TrimSpace(r.URL.Query().Get("search"))
		like := "%" + search + "%"
		rows, err := s.db.Query(`
			SELECT cpf, COALESCE(nome, ''), COALESCE(rg, ''), COALESCE(data_nascimento::text, ''),
			       COALESCE(genero, ''), COALESCE(estado_civil, ''), COALESCE(email, ''),
			       COALESCE(celular, ''), COALESCE(endereco, ''), COALESCE(contato_emergencia, ''),
			       COALESCE(tel_emergencia, ''), COALESCE(peso_inicial, 0), COALESCE(altura_inicial, 0),
			       COALESCE(restricoes, ''), COALESCE(plano, ''), COALESCE(data_inicio::text, ''),
			       COALESCE(objetivo, ''), COALESCE(status, '')
			  FROM alunos
			 WHERE $1 = '' OR nome ILIKE $2 OR cpf ILIKE $2
			 ORDER BY nome`, search, like)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		defer rows.Close()

		alunos := []models.Aluno{}
		for rows.Next() {
			aluno, err := scanAluno(rows)
			if err != nil {
				writeError(w, http.StatusInternalServerError, err)
				return
			}
			alunos = append(alunos, aluno)
		}
		writeJSON(w, http.StatusOK, alunos)

	case http.MethodPost:
		var aluno models.Aluno
		if !readJSON(w, r, &aluno) {
			return
		}
		if strings.TrimSpace(aluno.CPF) == "" || strings.TrimSpace(aluno.Nome) == "" {
			writeErrorMessage(w, http.StatusBadRequest, "cpf e nome sao obrigatorios")
			return
		}
		if err := s.saveAluno(aluno); err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusCreated, aluno)

	default:
		methodNotAllowed(w)
	}
}

func (s *Server) handleAlunoByCPF(w http.ResponseWriter, r *http.Request) {
	cpf, ok := pathTail(w, r, "/api/alunos/")
	if !ok {
		return
	}

	switch r.Method {
	case http.MethodGet:
		aluno, err := s.getAluno(cpf)
		if errors.Is(err, sql.ErrNoRows) {
			writeErrorMessage(w, http.StatusNotFound, "aluno nao encontrado")
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, aluno)

	case http.MethodPut:
		var aluno models.Aluno
		if !readJSON(w, r, &aluno) {
			return
		}
		aluno.CPF = cpf
		if err := s.saveAluno(aluno); err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, aluno)

	case http.MethodDelete:
		res, err := s.db.Exec(`DELETE FROM alunos WHERE cpf = $1`, cpf)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		if affected, _ := res.RowsAffected(); affected == 0 {
			writeErrorMessage(w, http.StatusNotFound, "aluno nao encontrado")
			return
		}
		w.WriteHeader(http.StatusNoContent)

	default:
		methodNotAllowed(w)
	}
}

func (s *Server) handleExercicios(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		search := strings.TrimSpace(r.URL.Query().Get("search"))
		grupo := strings.TrimSpace(r.URL.Query().Get("grupo"))
		like := "%" + search + "%"
		rows, err := s.db.Query(`
			SELECT id, COALESCE(nome, ''), COALESCE(grupo_muscular, ''), COALESCE(musculos_trabalhados, ''),
			       COALESCE(tipo_exercicio, ''), COALESCE(equipamento, ''), COALESCE(instrucoes, ''),
			       COALESCE(nivel_dificuldade, ''), COALESCE(imagem_path, '')
			  FROM exercicios
			 WHERE ($1 = '' OR nome ILIKE $2)
			   AND ($3 = '' OR grupo_muscular = $3)
			 ORDER BY nome`, search, like, grupo)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		defer rows.Close()

		exercicios := []models.Exercicio{}
		for rows.Next() {
			exercicio, err := scanExercicio(rows)
			if err != nil {
				writeError(w, http.StatusInternalServerError, err)
				return
			}
			exercicios = append(exercicios, exercicio)
		}
		writeJSON(w, http.StatusOK, exercicios)

	case http.MethodPost:
		var exercicio models.Exercicio
		if !readJSON(w, r, &exercicio) {
			return
		}
		if strings.TrimSpace(exercicio.Nome) == "" {
			writeErrorMessage(w, http.StatusBadRequest, "nome do exercicio e obrigatorio")
			return
		}
		id, err := s.createExercicio(exercicio)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		exercicio.ID = id
		writeJSON(w, http.StatusCreated, exercicio)

	default:
		methodNotAllowed(w)
	}
}

func (s *Server) handleExercicioByID(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "/api/exercicios/")
	if !ok {
		return
	}

	switch r.Method {
	case http.MethodGet:
		exercicio, err := s.getExercicio(id)
		if errors.Is(err, sql.ErrNoRows) {
			writeErrorMessage(w, http.StatusNotFound, "exercicio nao encontrado")
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, exercicio)

	case http.MethodPut:
		var exercicio models.Exercicio
		if !readJSON(w, r, &exercicio) {
			return
		}
		exercicio.ID = id
		if err := s.updateExercicio(exercicio); err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, exercicio)

	case http.MethodDelete:
		res, err := s.db.Exec(`DELETE FROM exercicios WHERE id = $1`, id)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		if affected, _ := res.RowsAffected(); affected == 0 {
			writeErrorMessage(w, http.StatusNotFound, "exercicio nao encontrado")
			return
		}
		w.WriteHeader(http.StatusNoContent)

	default:
		methodNotAllowed(w)
	}
}

func (s *Server) handleAvaliacoes(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		cpf := strings.TrimSpace(r.URL.Query().Get("cpf"))
		rows, err := s.db.Query(`
			SELECT id, COALESCE(cpf, ''), COALESCE(aluno_nome, ''), COALESCE(data_avaliacao::text, ''),
			       COALESCE(peso, 0), COALESCE(altura, 0), COALESCE(massa_gorda_percentual, 0),
			       COALESCE(massa_magra_percentual, 0), COALESCE(taxa_metabolica, 0),
			       COALESCE(idade_corporal, 0), COALESCE(anamnese, '{}'::jsonb)::text,
			       COALESCE(parq, '{}'::jsonb)::text, COALESCE(medidas, '{}'::jsonb)::text,
			       COALESCE(fotos_path, '[]'::jsonb)::text
			  FROM avaliacoes
			 WHERE $1 = '' OR cpf = $1
			 ORDER BY data_avaliacao DESC, id DESC`, cpf)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		defer rows.Close()

		avaliacoes := []models.Avaliacao{}
		for rows.Next() {
			avaliacao, err := scanAvaliacao(rows)
			if err != nil {
				writeError(w, http.StatusInternalServerError, err)
				return
			}
			avaliacoes = append(avaliacoes, avaliacao)
		}
		writeJSON(w, http.StatusOK, avaliacoes)

	case http.MethodPost:
		var avaliacao models.Avaliacao
		if !readJSON(w, r, &avaliacao) {
			return
		}
		id, err := s.createAvaliacao(avaliacao)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		avaliacao.ID = id
		writeJSON(w, http.StatusCreated, avaliacao)

	default:
		methodNotAllowed(w)
	}
}

func (s *Server) handleAvaliacaoByID(w http.ResponseWriter, r *http.Request) {
	tail, ok := pathTail(w, r, "/api/avaliacoes/")
	if !ok {
		return
	}
	parts := strings.Split(strings.Trim(tail, "/"), "/")
	id, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		writeErrorMessage(w, http.StatusBadRequest, "id invalido")
		return
	}
	if len(parts) > 1 {
		if len(parts) == 2 && parts[1] == "pdf" {
			if r.Method != http.MethodGet {
				methodNotAllowed(w)
				return
			}
			s.handleAvaliacaoPDF(w, r, id)
			return
		}
		writeErrorMessage(w, http.StatusBadRequest, "caminho invalido")
		return
	}

	switch r.Method {
	case http.MethodGet:
		avaliacao, err := s.getAvaliacao(id)
		if errors.Is(err, sql.ErrNoRows) {
			writeErrorMessage(w, http.StatusNotFound, "avaliacao nao encontrada")
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, avaliacao)

	case http.MethodPut:
		var avaliacao models.Avaliacao
		if !readJSON(w, r, &avaliacao) {
			return
		}
		avaliacao.ID = id
		if err := s.updateAvaliacao(avaliacao); err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, avaliacao)

	case http.MethodDelete:
		res, err := s.db.Exec(`DELETE FROM avaliacoes WHERE id = $1`, id)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		if affected, _ := res.RowsAffected(); affected == 0 {
			writeErrorMessage(w, http.StatusNotFound, "avaliacao nao encontrada")
			return
		}
		w.WriteHeader(http.StatusNoContent)

	default:
		methodNotAllowed(w)
	}
}

func (s *Server) handleAgenda(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		cpf := strings.TrimSpace(r.URL.Query().Get("cpf"))
		dataInicio := normalizeDate(r.URL.Query().Get("data_inicio"))
		dataFim := normalizeDate(r.URL.Query().Get("data_fim"))
		status := strings.TrimSpace(r.URL.Query().Get("status"))

		rows, err := s.db.Query(`
			SELECT id, COALESCE(cpf_aluno, ''), COALESCE(nome_aluno, ''),
			       COALESCE(data_agenda::text, ''), COALESCE(to_char(hora_inicio, 'HH24:MI'), ''),
			       COALESCE(to_char(hora_fim, 'HH24:MI'), ''), COALESCE(tipo, ''),
			       COALESCE(status, ''), COALESCE(observacoes, '')
			  FROM agenda
			 WHERE ($1 = '' OR cpf_aluno = $1)
			   AND ($2 = '' OR data_agenda >= NULLIF($2, '')::date)
			   AND ($3 = '' OR data_agenda <= NULLIF($3, '')::date)
			   AND ($4 = '' OR status = $4)
			 ORDER BY data_agenda ASC, hora_inicio ASC, id ASC`, cpf, dataInicio, dataFim, status)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		defer rows.Close()

		agenda := []models.AgendaItem{}
		for rows.Next() {
			item, err := scanAgenda(rows)
			if err != nil {
				writeError(w, http.StatusInternalServerError, err)
				return
			}
			agenda = append(agenda, item)
		}
		writeJSON(w, http.StatusOK, agenda)

	case http.MethodPost:
		var item models.AgendaItem
		if !readJSON(w, r, &item) {
			return
		}
		if strings.TrimSpace(item.NomeAluno) == "" || strings.TrimSpace(item.DataAgenda) == "" || strings.TrimSpace(item.HoraInicio) == "" {
			writeErrorMessage(w, http.StatusBadRequest, "aluno, data e hora inicial sao obrigatorios")
			return
		}
		id, err := s.createAgenda(item)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		item.ID = id
		writeJSON(w, http.StatusCreated, item)

	default:
		methodNotAllowed(w)
	}
}

func (s *Server) handleAgendaByID(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "/api/agenda/")
	if !ok {
		return
	}

	switch r.Method {
	case http.MethodGet:
		item, err := s.getAgenda(id)
		if errors.Is(err, sql.ErrNoRows) {
			writeErrorMessage(w, http.StatusNotFound, "compromisso nao encontrado")
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, item)

	case http.MethodPut:
		var item models.AgendaItem
		if !readJSON(w, r, &item) {
			return
		}
		item.ID = id
		if err := s.updateAgenda(item); err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, item)

	case http.MethodDelete:
		res, err := s.db.Exec(`DELETE FROM agenda WHERE id = $1`, id)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		if affected, _ := res.RowsAffected(); affected == 0 {
			writeErrorMessage(w, http.StatusNotFound, "compromisso nao encontrado")
			return
		}
		w.WriteHeader(http.StatusNoContent)

	default:
		methodNotAllowed(w)
	}
}

func (s *Server) handlePagamentos(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		cpf := strings.TrimSpace(r.URL.Query().Get("cpf"))
		rows, err := s.db.Query(`
			SELECT id, COALESCE(cpf, ''), COALESCE(aluno_nome, ''), COALESCE(data_pagamento::text, ''),
			       COALESCE(valor, 0), COALESCE(plano, ''), COALESCE(mes_referencia, ''),
			       COALESCE(status, ''), COALESCE(metodo, ''), COALESCE(observacoes, '')
			  FROM pagamentos
			 WHERE $1 = '' OR cpf = $1
			 ORDER BY data_pagamento DESC, id DESC`, cpf)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		defer rows.Close()

		pagamentos := []models.Pagamento{}
		for rows.Next() {
			pagamento, err := scanPagamento(rows)
			if err != nil {
				writeError(w, http.StatusInternalServerError, err)
				return
			}
			pagamentos = append(pagamentos, pagamento)
		}
		writeJSON(w, http.StatusOK, pagamentos)

	case http.MethodPost:
		var pagamento models.Pagamento
		if !readJSON(w, r, &pagamento) {
			return
		}
		if s.pagamentoDuplicado(pagamento.CPF, pagamento.MesReferencia) {
			writeErrorMessage(w, http.StatusConflict, "pagamento duplicado para este mes de referencia")
			return
		}
		id, err := s.createPagamento(pagamento)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		pagamento.ID = id
		writeJSON(w, http.StatusCreated, pagamento)

	default:
		methodNotAllowed(w)
	}
}

func (s *Server) handlePagamentoByID(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "/api/pagamentos/")
	if !ok {
		return
	}

	if r.Method != http.MethodDelete {
		methodNotAllowed(w)
		return
	}

	res, err := s.db.Exec(`DELETE FROM pagamentos WHERE id = $1`, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if affected, _ := res.RowsAffected(); affected == 0 {
		writeErrorMessage(w, http.StatusNotFound, "pagamento nao encontrado")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleFinanceiroStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}

	status, err := s.financeiroStatus()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, status)
}

func (s *Server) handleProdutos(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		rows, err := s.db.Query(`
			SELECT id, COALESCE(nome, ''), COALESCE(preco, 0), COALESCE(estoque, 0), COALESCE(categoria, '')
			  FROM produtos
			 ORDER BY nome`)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		defer rows.Close()

		produtos := []models.Produto{}
		for rows.Next() {
			produto, err := scanProduto(rows)
			if err != nil {
				writeError(w, http.StatusInternalServerError, err)
				return
			}
			produtos = append(produtos, produto)
		}
		writeJSON(w, http.StatusOK, produtos)

	case http.MethodPost:
		var produto models.Produto
		if !readJSON(w, r, &produto) {
			return
		}
		id, err := s.createProduto(produto)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		produto.ID = id
		writeJSON(w, http.StatusCreated, produto)

	default:
		methodNotAllowed(w)
	}
}

func (s *Server) handleProdutoByID(w http.ResponseWriter, r *http.Request) {
	tail, ok := pathTail(w, r, "/api/produtos/")
	if !ok {
		return
	}
	parts := strings.Split(strings.Trim(tail, "/"), "/")
	id, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		writeErrorMessage(w, http.StatusBadRequest, "id invalido")
		return
	}

	if len(parts) == 2 && parts[1] == "estoque" {
		if r.Method != http.MethodPatch {
			methodNotAllowed(w)
			return
		}
		var input struct {
			Estoque int64 `json:"estoque"`
		}
		if !readJSON(w, r, &input) {
			return
		}
		if _, err := s.db.Exec(`UPDATE produtos SET estoque = $1 WHERE id = $2`, input.Estoque, id); err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"id": id, "estoque": input.Estoque})
		return
	}

	switch r.Method {
	case http.MethodPut:
		var produto models.Produto
		if !readJSON(w, r, &produto) {
			return
		}
		produto.ID = id
		if err := s.updateProduto(produto); err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, produto)

	case http.MethodDelete:
		res, err := s.db.Exec(`DELETE FROM produtos WHERE id = $1`, id)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		if affected, _ := res.RowsAffected(); affected == 0 {
			writeErrorMessage(w, http.StatusNotFound, "produto nao encontrado")
			return
		}
		w.WriteHeader(http.StatusNoContent)

	default:
		methodNotAllowed(w)
	}
}

func (s *Server) handleVendas(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		rows, err := s.db.Query(`
			SELECT id, COALESCE(data_venda::text, ''), COALESCE(cpf_aluno, ''),
			       COALESCE(nome_aluno, ''), COALESCE(itens_json, '[]'::jsonb)::text,
			       COALESCE(valor_total, 0), COALESCE(metodo_pagamento, '')
			  FROM vendas
			 ORDER BY data_venda DESC, id DESC`)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		defer rows.Close()

		vendas := []models.Venda{}
		for rows.Next() {
			venda, err := scanVenda(rows)
			if err != nil {
				writeError(w, http.StatusInternalServerError, err)
				return
			}
			vendas = append(vendas, venda)
		}
		writeJSON(w, http.StatusOK, vendas)

	case http.MethodPost:
		var input models.VendaInput
		if !readJSON(w, r, &input) {
			return
		}
		id, err := s.createVenda(r, input)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"id": id})

	default:
		methodNotAllowed(w)
	}
}

func (s *Server) handleFichas(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		cpf := strings.TrimSpace(r.URL.Query().Get("cpf"))
		rows, err := s.db.Query(`
			SELECT id, COALESCE(cpf_aluno, ''), COALESCE(nome_aluno, ''), COALESCE(data_criacao::text, ''),
			       COALESCE(titulo, ''), COALESCE(exercicios_json, '[]'::jsonb)::text, COALESCE(observacoes, '')
			  FROM fichas_treino
			 WHERE $1 = '' OR cpf_aluno = $1
			 ORDER BY data_criacao DESC, id DESC`, cpf)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		defer rows.Close()

		fichas := []models.FichaTreino{}
		for rows.Next() {
			ficha, err := scanFicha(rows)
			if err != nil {
				writeError(w, http.StatusInternalServerError, err)
				return
			}
			fichas = append(fichas, ficha)
		}
		writeJSON(w, http.StatusOK, fichas)

	case http.MethodPost:
		var ficha models.FichaTreino
		if !readJSON(w, r, &ficha) {
			return
		}
		id, err := s.saveFicha(ficha)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		ficha.ID = id
		writeJSON(w, http.StatusCreated, ficha)

	default:
		methodNotAllowed(w)
	}
}

func (s *Server) handleFichaByID(w http.ResponseWriter, r *http.Request) {
	tail, ok := pathTail(w, r, "/api/fichas/")
	if !ok {
		return
	}
	parts := strings.Split(strings.Trim(tail, "/"), "/")
	id, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		writeErrorMessage(w, http.StatusBadRequest, "id invalido")
		return
	}
	if len(parts) > 1 {
		if len(parts) == 2 && parts[1] == "pdf" {
			if r.Method != http.MethodGet {
				methodNotAllowed(w)
				return
			}
			s.handleFichaPDF(w, r, id)
			return
		}
		writeErrorMessage(w, http.StatusBadRequest, "caminho invalido")
		return
	}

	switch r.Method {
	case http.MethodGet:
		ficha, err := s.getFichaCompleta(id)
		if errors.Is(err, sql.ErrNoRows) {
			writeErrorMessage(w, http.StatusNotFound, "ficha nao encontrada")
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, ficha)

	case http.MethodPut:
		var ficha models.FichaTreino
		if !readJSON(w, r, &ficha) {
			return
		}
		ficha.ID = id
		if _, err := s.saveFicha(ficha); err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, ficha)

	case http.MethodDelete:
		res, err := s.db.Exec(`DELETE FROM fichas_treino WHERE id = $1`, id)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		if affected, _ := res.RowsAffected(); affected == 0 {
			writeErrorMessage(w, http.StatusNotFound, "ficha nao encontrada")
			return
		}
		w.WriteHeader(http.StatusNoContent)

	default:
		methodNotAllowed(w)
	}
}

func (s *Server) getAluno(cpf string) (models.Aluno, error) {
	return scanAluno(s.db.QueryRow(`
		SELECT cpf, COALESCE(nome, ''), COALESCE(rg, ''), COALESCE(data_nascimento::text, ''),
		       COALESCE(genero, ''), COALESCE(estado_civil, ''), COALESCE(email, ''),
		       COALESCE(celular, ''), COALESCE(endereco, ''), COALESCE(contato_emergencia, ''),
		       COALESCE(tel_emergencia, ''), COALESCE(peso_inicial, 0), COALESCE(altura_inicial, 0),
		       COALESCE(restricoes, ''), COALESCE(plano, ''), COALESCE(data_inicio::text, ''),
		       COALESCE(objetivo, ''), COALESCE(status, '')
		  FROM alunos
		 WHERE cpf = $1`, cpf))
}

func (s *Server) saveAluno(a models.Aluno) error {
	_, err := s.db.Exec(`
		INSERT INTO alunos (
			cpf, nome, rg, data_nascimento, genero, estado_civil, email, celular, endereco,
			contato_emergencia, tel_emergencia, peso_inicial, altura_inicial, restricoes,
			plano, data_inicio, objetivo, status
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18)
		ON CONFLICT (cpf) DO UPDATE SET
			nome = EXCLUDED.nome,
			rg = EXCLUDED.rg,
			data_nascimento = EXCLUDED.data_nascimento,
			genero = EXCLUDED.genero,
			estado_civil = EXCLUDED.estado_civil,
			email = EXCLUDED.email,
			celular = EXCLUDED.celular,
			endereco = EXCLUDED.endereco,
			contato_emergencia = EXCLUDED.contato_emergencia,
			tel_emergencia = EXCLUDED.tel_emergencia,
			peso_inicial = EXCLUDED.peso_inicial,
			altura_inicial = EXCLUDED.altura_inicial,
			restricoes = EXCLUDED.restricoes,
			plano = EXCLUDED.plano,
			data_inicio = EXCLUDED.data_inicio,
			objetivo = EXCLUDED.objetivo,
			status = EXCLUDED.status`,
		a.CPF, a.Nome, a.RG, dateOrNil(a.DataNascimento), a.Genero, a.EstadoCivil, a.Email,
		a.Celular, a.Endereco, a.ContatoEmergencia, a.TelEmergencia, a.PesoInicial,
		a.AlturaInicial, a.Restricoes, a.Plano, dateOrNil(a.DataInicio), a.Objetivo, a.Status,
	)
	return err
}

func (s *Server) createExercicio(e models.Exercicio) (int64, error) {
	var id int64
	err := s.db.QueryRow(`
		INSERT INTO exercicios (
			nome, grupo_muscular, musculos_trabalhados, tipo_exercicio,
			equipamento, instrucoes, nivel_dificuldade, imagem_path
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id`,
		e.Nome, e.GrupoMuscular, e.MusculosTrabalhados, e.TipoExercicio,
		e.Equipamento, e.Instrucoes, e.NivelDificuldade, e.ImagemPath,
	).Scan(&id)
	return id, err
}

func (s *Server) getExercicio(id int64) (models.Exercicio, error) {
	return scanExercicio(s.db.QueryRow(`
		SELECT id, COALESCE(nome, ''), COALESCE(grupo_muscular, ''), COALESCE(musculos_trabalhados, ''),
		       COALESCE(tipo_exercicio, ''), COALESCE(equipamento, ''), COALESCE(instrucoes, ''),
		       COALESCE(nivel_dificuldade, ''), COALESCE(imagem_path, '')
		  FROM exercicios
		 WHERE id = $1`, id))
}

func (s *Server) updateExercicio(e models.Exercicio) error {
	_, err := s.db.Exec(`
		UPDATE exercicios
		   SET nome = $1,
		       grupo_muscular = $2,
		       musculos_trabalhados = $3,
		       tipo_exercicio = $4,
		       equipamento = $5,
		       instrucoes = $6,
		       nivel_dificuldade = $7,
		       imagem_path = $8
		 WHERE id = $9`,
		e.Nome, e.GrupoMuscular, e.MusculosTrabalhados, e.TipoExercicio,
		e.Equipamento, e.Instrucoes, e.NivelDificuldade, e.ImagemPath, e.ID,
	)
	return err
}

func (s *Server) createAvaliacao(a models.Avaliacao) (int64, error) {
	var id int64
	err := s.db.QueryRow(`
		INSERT INTO avaliacoes (
			cpf, aluno_nome, data_avaliacao, peso, altura, massa_gorda_percentual,
			massa_magra_percentual, taxa_metabolica, idade_corporal, anamnese, parq,
			medidas, fotos_path
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10::jsonb, $11::jsonb, $12::jsonb, $13::jsonb)
		RETURNING id`,
		a.CPF, a.AlunoNome, dateOrToday(a.DataAvaliacao), a.Peso, a.Altura,
		a.MassaGordaPercentual, a.MassaMagraPercentual, a.TaxaMetabolica, a.IdadeCorporal,
		jsonString(a.Anamnese, "{}"), jsonString(a.PARQ, "{}"), jsonString(a.Medidas, "{}"),
		jsonString(a.FotosPath, "[]"),
	).Scan(&id)
	return id, err
}

func (s *Server) getAvaliacao(id int64) (models.Avaliacao, error) {
	return scanAvaliacao(s.db.QueryRow(`
		SELECT id, COALESCE(cpf, ''), COALESCE(aluno_nome, ''), COALESCE(data_avaliacao::text, ''),
		       COALESCE(peso, 0), COALESCE(altura, 0), COALESCE(massa_gorda_percentual, 0),
		       COALESCE(massa_magra_percentual, 0), COALESCE(taxa_metabolica, 0),
		       COALESCE(idade_corporal, 0), COALESCE(anamnese, '{}'::jsonb)::text,
		       COALESCE(parq, '{}'::jsonb)::text, COALESCE(medidas, '{}'::jsonb)::text,
		       COALESCE(fotos_path, '[]'::jsonb)::text
		  FROM avaliacoes
		 WHERE id = $1`, id))
}

func (s *Server) updateAvaliacao(a models.Avaliacao) error {
	_, err := s.db.Exec(`
		UPDATE avaliacoes
		   SET cpf = $1,
		       aluno_nome = $2,
		       data_avaliacao = $3,
		       peso = $4,
		       altura = $5,
		       massa_gorda_percentual = $6,
		       massa_magra_percentual = $7,
		       taxa_metabolica = $8,
		       idade_corporal = $9,
		       anamnese = $10::jsonb,
		       parq = $11::jsonb,
		       medidas = $12::jsonb,
		       fotos_path = $13::jsonb
		 WHERE id = $14`,
		a.CPF, a.AlunoNome, dateOrToday(a.DataAvaliacao), a.Peso, a.Altura,
		a.MassaGordaPercentual, a.MassaMagraPercentual, a.TaxaMetabolica, a.IdadeCorporal,
		jsonString(a.Anamnese, "{}"), jsonString(a.PARQ, "{}"), jsonString(a.Medidas, "{}"),
		jsonString(a.FotosPath, "[]"), a.ID,
	)
	return err
}

func (s *Server) createAgenda(a models.AgendaItem) (int64, error) {
	var id int64
	err := s.db.QueryRow(`
		INSERT INTO agenda (
			cpf_aluno, nome_aluno, data_agenda, hora_inicio, hora_fim, tipo, status, observacoes
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id`,
		a.CPFAluno, a.NomeAluno, dateOrToday(a.DataAgenda), timeOrNil(a.HoraInicio),
		timeOrNil(a.HoraFim), defaultText(a.Tipo, "Treino"), defaultText(a.Status, "Agendado"),
		a.Observacoes,
	).Scan(&id)
	return id, err
}

func (s *Server) getAgenda(id int64) (models.AgendaItem, error) {
	return scanAgenda(s.db.QueryRow(`
		SELECT id, COALESCE(cpf_aluno, ''), COALESCE(nome_aluno, ''),
		       COALESCE(data_agenda::text, ''), COALESCE(to_char(hora_inicio, 'HH24:MI'), ''),
		       COALESCE(to_char(hora_fim, 'HH24:MI'), ''), COALESCE(tipo, ''),
		       COALESCE(status, ''), COALESCE(observacoes, '')
		  FROM agenda
		 WHERE id = $1`, id))
}

func (s *Server) updateAgenda(a models.AgendaItem) error {
	_, err := s.db.Exec(`
		UPDATE agenda
		   SET cpf_aluno = $1,
		       nome_aluno = $2,
		       data_agenda = $3,
		       hora_inicio = $4,
		       hora_fim = $5,
		       tipo = $6,
		       status = $7,
		       observacoes = $8
		 WHERE id = $9`,
		a.CPFAluno, a.NomeAluno, dateOrToday(a.DataAgenda), timeOrNil(a.HoraInicio),
		timeOrNil(a.HoraFim), defaultText(a.Tipo, "Treino"), defaultText(a.Status, "Agendado"),
		a.Observacoes, a.ID,
	)
	return err
}

func (s *Server) pagamentoDuplicado(cpf string, mesReferencia string) bool {
	var exists bool
	_ = s.db.QueryRow(
		`SELECT EXISTS (SELECT 1 FROM pagamentos WHERE cpf = $1 AND mes_referencia = $2)`,
		cpf,
		mesReferencia,
	).Scan(&exists)
	return exists
}

func (s *Server) createPagamento(p models.Pagamento) (int64, error) {
	var id int64
	err := s.db.QueryRow(`
		INSERT INTO pagamentos (
			cpf, aluno_nome, data_pagamento, valor, plano, mes_referencia, status, metodo, observacoes
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id`,
		p.CPF, p.AlunoNome, dateOrToday(p.DataPagamento), p.Valor, p.Plano,
		p.MesReferencia, p.Status, p.Metodo, p.Observacoes,
	).Scan(&id)
	return id, err
}

func (s *Server) financeiroStatus() ([]models.FinanceiroStatus, error) {
	rows, err := s.db.Query(`
		SELECT COALESCE(nome, ''), cpf, COALESCE(plano, ''), COALESCE(celular, '')
		  FROM alunos
		 WHERE status = 'Ativo'
		 ORDER BY nome`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	hoje := time.Now()
	resultado := []models.FinanceiroStatus{}
	for rows.Next() {
		var item models.FinanceiroStatus
		if err := rows.Scan(&item.Nome, &item.CPF, &item.Plano, &item.Celular); err != nil {
			return nil, err
		}

		var mes, data sql.NullString
		err := s.db.QueryRow(`
			SELECT COALESCE(mes_referencia, ''), COALESCE(data_pagamento::text, '')
			  FROM pagamentos
			 WHERE cpf = $1
			 ORDER BY data_pagamento DESC, id DESC
			 LIMIT 1`, item.CPF).Scan(&mes, &data)

		item.UltimoMes = "---"
		item.StatusFinanceiro = "Sem registro"
		if err == nil {
			item.UltimoMes = mes.String
			item.DataUltimo = data.String
			if vencimento, ok := proximoVencimento(data.String); ok {
				item.Vencimento = vencimento.Format("2006-01-02")
				if hoje.After(vencimento) {
					item.StatusFinanceiro = "Atrasado"
					item.DiasAtraso = int(hoje.Sub(vencimento).Hours() / 24)
				} else {
					item.StatusFinanceiro = "Em dia"
				}
			}
		} else if !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}

		resultado = append(resultado, item)
	}

	return resultado, rows.Err()
}

func (s *Server) createProduto(p models.Produto) (int64, error) {
	var id int64
	err := s.db.QueryRow(`
		INSERT INTO produtos (nome, preco, estoque, categoria)
		VALUES ($1, $2, $3, $4)
		RETURNING id`, p.Nome, p.Preco, p.Estoque, p.Categoria).Scan(&id)
	return id, err
}

func (s *Server) updateProduto(p models.Produto) error {
	_, err := s.db.Exec(`
		UPDATE produtos
		   SET nome = $1,
		       preco = $2,
		       estoque = $3,
		       categoria = $4
		 WHERE id = $5`,
		p.Nome, p.Preco, p.Estoque, p.Categoria, p.ID,
	)
	return err
}

func (s *Server) createVenda(r *http.Request, input models.VendaInput) (int64, error) {
	if input.DataVenda == "" {
		input.DataVenda = time.Now().Format("2006-01-02")
	}
	if len(input.Itens) == 0 {
		return 0, errors.New("a venda precisa ter pelo menos um item")
	}

	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	normalizedItems := make([]models.VendaItem, 0, len(input.Itens))
	total := 0.0

	for _, item := range input.Itens {
		if item.ID <= 0 {
			return 0, errors.New("item da venda sem produto valido")
		}
		if item.Qtd <= 0 {
			return 0, fmt.Errorf("quantidade invalida para o produto %d", item.ID)
		}

		var nome string
		var estoque int64
		var preco float64
		err := tx.QueryRowContext(r.Context(),
			`SELECT COALESCE(nome, ''), COALESCE(estoque, 0), COALESCE(preco, 0)
			   FROM produtos
			  WHERE id = $1
			  FOR UPDATE`,
			item.ID,
		).Scan(&nome, &estoque, &preco)
		if errors.Is(err, sql.ErrNoRows) {
			return 0, fmt.Errorf("produto %d nao encontrado", item.ID)
		}
		if err != nil {
			return 0, err
		}
		if estoque < item.Qtd {
			return 0, fmt.Errorf("estoque insuficiente para %s: disponivel %d, solicitado %d", nome, estoque, item.Qtd)
		}

		if strings.TrimSpace(item.Nome) == "" {
			item.Nome = nome
		}
		if item.PrecoUnit <= 0 {
			item.PrecoUnit = preco
		}
		item.Subtotal = item.PrecoUnit * float64(item.Qtd)
		total += item.Subtotal
		normalizedItems = append(normalizedItems, item)
	}
	input.Itens = normalizedItems
	input.ValorTotal = total

	itensJSON, err := json.Marshal(input.Itens)
	if err != nil {
		return 0, err
	}

	var id int64
	if err := tx.QueryRowContext(r.Context(), `
		INSERT INTO vendas (data_venda, cpf_aluno, nome_aluno, itens_json, valor_total, metodo_pagamento)
		VALUES ($1, $2, $3, $4::jsonb, $5, $6)
		RETURNING id`,
		dateOrToday(input.DataVenda), input.CPFAluno, input.NomeAluno, string(itensJSON),
		input.ValorTotal, input.MetodoPagamento,
	).Scan(&id); err != nil {
		return 0, err
	}

	for _, item := range input.Itens {
		if _, err := tx.ExecContext(r.Context(),
			`UPDATE produtos SET estoque = estoque - $1 WHERE id = $2`,
			item.Qtd,
			item.ID,
		); err != nil {
			return 0, err
		}
	}

	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return id, nil
}

func (s *Server) saveFicha(f models.FichaTreino) (int64, error) {
	if f.DataCriacao == "" {
		f.DataCriacao = time.Now().Format("2006-01-02")
	}

	if f.ID > 0 {
		_, err := s.db.Exec(`
			UPDATE fichas_treino
			   SET cpf_aluno = $1,
			       nome_aluno = $2,
			       data_criacao = $3,
			       titulo = $4,
			       exercicios_json = $5::jsonb,
			       observacoes = $6
			 WHERE id = $7`,
			f.CPFAluno, f.NomeAluno, dateOrToday(f.DataCriacao), f.Titulo,
			jsonString(f.Exercicios, "[]"), f.Observacoes, f.ID,
		)
		return f.ID, err
	}

	var id int64
	err := s.db.QueryRow(`
		INSERT INTO fichas_treino (cpf_aluno, nome_aluno, data_criacao, titulo, exercicios_json, observacoes)
		VALUES ($1, $2, $3, $4, $5::jsonb, $6)
		RETURNING id`,
		f.CPFAluno, f.NomeAluno, dateOrToday(f.DataCriacao), f.Titulo,
		jsonString(f.Exercicios, "[]"), f.Observacoes,
	).Scan(&id)
	return id, err
}

func (s *Server) getFichaCompleta(id int64) (models.FichaCompleta, error) {
	ficha, err := scanFicha(s.db.QueryRow(`
		SELECT id, COALESCE(cpf_aluno, ''), COALESCE(nome_aluno, ''), COALESCE(data_criacao::text, ''),
		       COALESCE(titulo, ''), COALESCE(exercicios_json, '[]'::jsonb)::text, COALESCE(observacoes, '')
		  FROM fichas_treino
		 WHERE id = $1`, id))
	if err != nil {
		return models.FichaCompleta{}, err
	}

	var itens []struct {
		ID     int64  `json:"id"`
		Series string `json:"series"`
		Reps   string `json:"reps"`
		Carga  string `json:"carga"`
		Obs    string `json:"obs"`
	}
	if err := json.Unmarshal(ficha.Exercicios, &itens); err != nil {
		return models.FichaCompleta{}, err
	}

	completa := models.FichaCompleta{FichaTreino: ficha, ExerciciosCompletos: []models.FichaExercicio{}}
	for _, item := range itens {
		exercicio, err := s.getExercicio(item.ID)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return models.FichaCompleta{}, err
		}
		completa.ExerciciosCompletos = append(completa.ExerciciosCompletos, models.FichaExercicio{
			Exercicio: exercicio,
			Series:    item.Series,
			Reps:      item.Reps,
			Carga:     item.Carga,
			Obs:       item.Obs,
		})
	}

	return completa, nil
}

func scanAluno(row scanner) (models.Aluno, error) {
	var a models.Aluno
	err := row.Scan(
		&a.CPF, &a.Nome, &a.RG, &a.DataNascimento, &a.Genero, &a.EstadoCivil,
		&a.Email, &a.Celular, &a.Endereco, &a.ContatoEmergencia, &a.TelEmergencia,
		&a.PesoInicial, &a.AlturaInicial, &a.Restricoes, &a.Plano, &a.DataInicio,
		&a.Objetivo, &a.Status,
	)
	return a, err
}

func scanExercicio(row scanner) (models.Exercicio, error) {
	var e models.Exercicio
	err := row.Scan(
		&e.ID, &e.Nome, &e.GrupoMuscular, &e.MusculosTrabalhados, &e.TipoExercicio,
		&e.Equipamento, &e.Instrucoes, &e.NivelDificuldade, &e.ImagemPath,
	)
	return e, err
}

func scanAvaliacao(row scanner) (models.Avaliacao, error) {
	var a models.Avaliacao
	var anamnese, parq, medidas, fotos string
	err := row.Scan(
		&a.ID, &a.CPF, &a.AlunoNome, &a.DataAvaliacao, &a.Peso, &a.Altura,
		&a.MassaGordaPercentual, &a.MassaMagraPercentual, &a.TaxaMetabolica,
		&a.IdadeCorporal, &anamnese, &parq, &medidas, &fotos,
	)
	a.Anamnese = rawJSON(anamnese, "{}")
	a.PARQ = rawJSON(parq, "{}")
	a.Medidas = rawJSON(medidas, "{}")
	a.FotosPath = rawJSON(fotos, "[]")
	return a, err
}

func scanAgenda(row scanner) (models.AgendaItem, error) {
	var a models.AgendaItem
	err := row.Scan(
		&a.ID, &a.CPFAluno, &a.NomeAluno, &a.DataAgenda, &a.HoraInicio,
		&a.HoraFim, &a.Tipo, &a.Status, &a.Observacoes,
	)
	return a, err
}

func scanPagamento(row scanner) (models.Pagamento, error) {
	var p models.Pagamento
	err := row.Scan(
		&p.ID, &p.CPF, &p.AlunoNome, &p.DataPagamento, &p.Valor, &p.Plano,
		&p.MesReferencia, &p.Status, &p.Metodo, &p.Observacoes,
	)
	return p, err
}

func scanProduto(row scanner) (models.Produto, error) {
	var p models.Produto
	err := row.Scan(&p.ID, &p.Nome, &p.Preco, &p.Estoque, &p.Categoria)
	return p, err
}

func scanVenda(row scanner) (models.Venda, error) {
	var v models.Venda
	var itens string
	err := row.Scan(&v.ID, &v.DataVenda, &v.CPFAluno, &v.NomeAluno, &itens, &v.ValorTotal, &v.MetodoPagamento)
	v.Itens = rawJSON(itens, "[]")
	return v, err
}

func scanFicha(row scanner) (models.FichaTreino, error) {
	var f models.FichaTreino
	var exercicios string
	err := row.Scan(&f.ID, &f.CPFAluno, &f.NomeAluno, &f.DataCriacao, &f.Titulo, &exercicios, &f.Observacoes)
	f.Exercicios = rawJSON(exercicios, "[]")
	return f, err
}

func dateOrNil(value string) any {
	value = normalizeDate(value)
	if value == "" {
		return nil
	}
	return value
}

func dateOrToday(value string) string {
	value = normalizeDate(value)
	if value == "" {
		return time.Now().Format("2006-01-02")
	}
	return value
}

func timeOrNil(value string) any {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	if len(value) >= 5 {
		return value[:5]
	}
	return value
}

func defaultText(value string, fallback string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return fallback
	}
	return value
}

func normalizeDate(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if len(value) >= 10 && value[4] == '-' {
		return value[:10]
	}
	if parsed, err := time.Parse("02/01/2006", value); err == nil {
		return parsed.Format("2006-01-02")
	}
	if parsed, err := time.Parse(time.RFC3339, value); err == nil {
		return parsed.Format("2006-01-02")
	}
	return value
}

func proximoVencimento(value string) (time.Time, bool) {
	parsed, err := time.Parse("2006-01-02", normalizeDate(value))
	if err != nil {
		return time.Time{}, false
	}
	ano, mes, dia := parsed.Date()
	mes++
	if mes > time.December {
		mes = time.January
		ano++
	}

	ultimoDia := time.Date(ano, mes+1, 0, 0, 0, 0, 0, parsed.Location()).Day()
	if dia > ultimoDia {
		dia = ultimoDia
	}

	return time.Date(ano, mes, dia, 23, 59, 59, 0, parsed.Location()), true
}

func rawJSON(value string, fallback string) json.RawMessage {
	value = strings.TrimSpace(value)
	if value == "" {
		value = fallback
	}
	return json.RawMessage(value)
}

func jsonString(value json.RawMessage, fallback string) string {
	value = json.RawMessage(strings.TrimSpace(string(value)))
	if len(value) == 0 {
		return fallback
	}
	if !json.Valid(value) {
		return fallback
	}
	return string(value)
}

func readJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	defer r.Body.Close()
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeErrorMessage(w, status, err.Error())
}

func writeErrorMessage(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func methodNotAllowed(w http.ResponseWriter) {
	writeErrorMessage(w, http.StatusMethodNotAllowed, "metodo nao permitido")
}

func pathTail(w http.ResponseWriter, r *http.Request, prefix string) (string, bool) {
	tail := strings.TrimPrefix(r.URL.Path, prefix)
	if tail == "" || tail == r.URL.Path {
		writeErrorMessage(w, http.StatusBadRequest, "caminho invalido")
		return "", false
	}
	decoded, err := url.PathUnescape(strings.Trim(tail, "/"))
	if err != nil {
		writeErrorMessage(w, http.StatusBadRequest, "caminho invalido")
		return "", false
	}
	return decoded, true
}

func pathID(w http.ResponseWriter, r *http.Request, prefix string) (int64, bool) {
	tail, ok := pathTail(w, r, prefix)
	if !ok {
		return 0, false
	}
	id, err := strconv.ParseInt(strings.Trim(tail, "/"), 10, 64)
	if err != nil {
		writeErrorMessage(w, http.StatusBadRequest, "id invalido")
		return 0, false
	}
	return id, true
}

func cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
