package app

import (
	"database/sql"
	"encoding/json"
	"math/rand"
	"net/http"
	"strings"
	"time"

	"leticia-personal/backend/internal/models"
)

type gerarTreinoInput struct {
	CPF         string `json:"cpf"`
	Nivel       string `json:"nivel"`
	Tipo        string `json:"tipo"`
	Quantidade  int    `json:"quantidade"`
	Titulo      string `json:"titulo"`
	Observacoes string `json:"observacoes"`
}

type treinoItem struct {
	ID     int64  `json:"id"`
	Nome   string `json:"nome"`
	Series string `json:"series"`
	Reps   string `json:"reps"`
	Carga  string `json:"carga"`
	Obs    string `json:"obs"`
}

type gerarTreinoOutput struct {
	CPF        string       `json:"cpf"`
	Aluno      string       `json:"aluno"`
	Objetivo   string       `json:"objetivo"`
	Restricoes string       `json:"restricoes"`
	Nivel      string       `json:"nivel"`
	Tipo       string       `json:"tipo"`
	Titulo     string       `json:"titulo"`
	Exercicios []treinoItem `json:"exercicios"`
}

type gerarTreinoSalvarOutput struct {
	gerarTreinoOutput
	FichaID int64 `json:"ficha_id"`
}

func (s *Server) handleGerarTreino(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}

	var input gerarTreinoInput
	if !readJSON(w, r, &input) {
		return
	}

	input.CPF = strings.TrimSpace(input.CPF)
	if input.CPF == "" {
		writeErrorMessage(w, http.StatusBadRequest, "cpf e obrigatorio")
		return
	}
	if input.Nivel == "" {
		input.Nivel = "Intermediario"
	}
	if input.Tipo == "" {
		input.Tipo = "Full Body"
	}
	if input.Quantidade <= 0 {
		input.Quantidade = 8
	}
	if input.Quantidade < 4 {
		input.Quantidade = 4
	}
	if input.Quantidade > 15 {
		input.Quantidade = 15
	}

	output, err := s.gerarTreino(input)
	if err != nil {
		if err == sql.ErrNoRows {
			writeErrorMessage(w, http.StatusNotFound, "aluno nao encontrado")
			return
		}
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, output)
}

func (s *Server) handleGerarTreinoSalvar(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}

	var input gerarTreinoInput
	if !readJSON(w, r, &input) {
		return
	}

	input.CPF = strings.TrimSpace(input.CPF)
	if input.CPF == "" {
		writeErrorMessage(w, http.StatusBadRequest, "cpf e obrigatorio")
		return
	}

	output, err := s.gerarTreino(normalizeGerarTreinoInput(input))
	if err != nil {
		if err == sql.ErrNoRows {
			writeErrorMessage(w, http.StatusNotFound, "aluno nao encontrado")
			return
		}
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if len(output.Exercicios) == 0 {
		writeErrorMessage(w, http.StatusUnprocessableEntity, "nenhum exercicio encontrado para os filtros informados")
		return
	}

	if strings.TrimSpace(input.Titulo) != "" {
		output.Titulo = strings.TrimSpace(input.Titulo)
	}

	exerciciosJSON, err := json.Marshal(output.Exercicios)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}

	ficha := models.FichaTreino{
		CPFAluno:    output.CPF,
		NomeAluno:   output.Aluno,
		DataCriacao: time.Now().Format("2006-01-02"),
		Titulo:      output.Titulo,
		Exercicios:  exerciciosJSON,
		Observacoes: strings.TrimSpace(input.Observacoes),
	}
	id, err := s.saveFicha(ficha)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}

	writeJSON(w, http.StatusCreated, gerarTreinoSalvarOutput{
		gerarTreinoOutput: output,
		FichaID:           id,
	})
}

func (s *Server) gerarTreino(input gerarTreinoInput) (gerarTreinoOutput, error) {
	input = normalizeGerarTreinoInput(input)
	aluno, err := s.getAluno(input.CPF)
	if err != nil {
		return gerarTreinoOutput{}, err
	}

	grupos, tituloBase := gruposParaTreino(input.Tipo)
	exercicios, err := s.exerciciosPorGrupos(grupos)
	if err != nil {
		return gerarTreinoOutput{}, err
	}

	candidatos := make([]models.Exercicio, 0, len(exercicios))
	for _, ex := range exercicios {
		if !nivelPermitido(input.Nivel, ex.NivelDificuldade) {
			continue
		}
		if exercicioRisco(aluno.Restricoes, ex) {
			continue
		}
		candidatos = append(candidatos, ex)
	}

	compostos := []models.Exercicio{}
	outros := []models.Exercicio{}
	for _, ex := range candidatos {
		if strings.EqualFold(ex.TipoExercicio, "Composto") {
			compostos = append(compostos, ex)
		} else {
			outros = append(outros, ex)
		}
	}

	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	rng.Shuffle(len(compostos), func(i, j int) { compostos[i], compostos[j] = compostos[j], compostos[i] })
	rng.Shuffle(len(outros), func(i, j int) { outros[i], outros[j] = outros[j], outros[i] })

	selecionados := []models.Exercicio{}
	qtdCompostos := input.Quantidade * 40 / 100
	selecionados = appendLimit(selecionados, compostos, qtdCompostos)
	restante := input.Quantidade - len(selecionados)

	poolRestante := make([]models.Exercicio, 0, len(candidatos))
	selecionadosIDs := map[int64]bool{}
	for _, ex := range selecionados {
		selecionadosIDs[ex.ID] = true
	}
	for _, ex := range append(compostos, outros...) {
		if !selecionadosIDs[ex.ID] {
			poolRestante = append(poolRestante, ex)
		}
	}
	selecionados = appendLimit(selecionados, poolRestante, restante)

	series, reps, obs := prescricaoPorObjetivo(aluno.Objetivo)
	items := make([]treinoItem, 0, len(selecionados))
	for _, ex := range selecionados {
		items = append(items, treinoItem{
			ID:     ex.ID,
			Nome:   ex.Nome,
			Series: series,
			Reps:   reps,
			Carga:  "",
			Obs:    obs,
		})
	}

	titulo := tituloBase
	if strings.TrimSpace(aluno.Objetivo) != "" {
		titulo += " (" + aluno.Objetivo + ")"
	}

	return gerarTreinoOutput{
		CPF:        aluno.CPF,
		Aluno:      aluno.Nome,
		Objetivo:   aluno.Objetivo,
		Restricoes: aluno.Restricoes,
		Nivel:      input.Nivel,
		Tipo:       input.Tipo,
		Titulo:     titulo,
		Exercicios: items,
	}, nil
}

func normalizeGerarTreinoInput(input gerarTreinoInput) gerarTreinoInput {
	input.CPF = strings.TrimSpace(input.CPF)
	if input.Nivel == "" {
		input.Nivel = "Intermediario"
	}
	if input.Tipo == "" {
		input.Tipo = "Full Body"
	}
	if input.Quantidade <= 0 {
		input.Quantidade = 8
	}
	if input.Quantidade < 4 {
		input.Quantidade = 4
	}
	if input.Quantidade > 15 {
		input.Quantidade = 15
	}
	return input
}

func (s *Server) exerciciosPorGrupos(grupos []string) ([]models.Exercicio, error) {
	if len(grupos) == 0 {
		rows, err := s.db.Query(`
			SELECT id, COALESCE(nome, ''), COALESCE(grupo_muscular, ''), COALESCE(musculos_trabalhados, ''),
			       COALESCE(tipo_exercicio, ''), COALESCE(equipamento, ''), COALESCE(instrucoes, ''),
			       COALESCE(nivel_dificuldade, ''), COALESCE(imagem_path, '')
			  FROM exercicios
			 ORDER BY nome`)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		return scanExercicios(rows)
	}

	payload, err := json.Marshal(grupos)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.Query(`
		SELECT id, COALESCE(nome, ''), COALESCE(grupo_muscular, ''), COALESCE(musculos_trabalhados, ''),
		       COALESCE(tipo_exercicio, ''), COALESCE(equipamento, ''), COALESCE(instrucoes, ''),
		       COALESCE(nivel_dificuldade, ''), COALESCE(imagem_path, '')
		  FROM exercicios
		 WHERE grupo_muscular IN (
		       SELECT jsonb_array_elements_text($1::jsonb)
		 )
		 ORDER BY nome`, string(payload))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanExercicios(rows)
}

func scanExercicios(rows *sql.Rows) ([]models.Exercicio, error) {
	result := []models.Exercicio{}
	for rows.Next() {
		ex, err := scanExercicio(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, ex)
	}
	return result, rows.Err()
}

func gruposParaTreino(tipo string) ([]string, string) {
	t := strings.ToLower(tipo)
	switch {
	case strings.Contains(t, "superior"):
		return []string{"Peitoral", "Costas", "Ombros", "Biceps", "Bíceps", "BÃ­ceps", "Triceps", "Tríceps", "TrÃ­ceps", "Trapézio", "TrapÃ©zio"}, "Treino A - Superiores"
	case strings.Contains(t, "inferior"):
		return []string{"Pernas", "Quadríceps", "QuadrÃ­ceps", "Posterior de Coxa", "Glúteos", "GlÃºteos", "Panturrilha", "Adutores"}, "Treino B - Inferiores"
	case strings.Contains(t, "push"):
		return []string{"Peitoral", "Ombros", "Triceps", "Tríceps", "TrÃ­ceps", "Quadríceps", "QuadrÃ­ceps"}, "Treino Push"
	case strings.Contains(t, "pull") || strings.Contains(t, "puxar"):
		return []string{"Costas", "Biceps", "Bíceps", "BÃ­ceps", "Posterior de Coxa", "Glúteos", "GlÃºteos", "Trapézio", "TrapÃ©zio"}, "Treino Pull"
	default:
		return []string{"Peitoral", "Costas", "Pernas", "Ombros", "Biceps", "Bíceps", "BÃ­ceps", "Triceps", "Tríceps", "TrÃ­ceps", "Abdômen", "AbdÃ´men"}, "Treino Full Body"
	}
}

func nivelPermitido(nivelAluno string, nivelExercicio string) bool {
	nivelAluno = strings.ToLower(nivelAluno)
	nivelExercicio = strings.ToLower(nivelExercicio)

	if strings.Contains(nivelAluno, "iniciante") {
		return strings.Contains(nivelExercicio, "iniciante")
	}
	if strings.Contains(nivelAluno, "intermedi") {
		return !strings.Contains(nivelExercicio, "avanc") && !strings.Contains(nivelExercicio, "avan")
	}
	return true
}

func exercicioRisco(restricoes string, ex models.Exercicio) bool {
	r := strings.ToLower(restricoes)
	if strings.TrimSpace(r) == "" {
		return false
	}
	nome := strings.ToLower(ex.Nome)
	equipamento := strings.ToLower(ex.Equipamento)

	if (strings.Contains(r, "lombar") || strings.Contains(r, "coluna") || strings.Contains(r, "hernia")) &&
		(strings.Contains(nome, "terra") || strings.Contains(nome, "remada curvada") || strings.Contains(nome, "agachamento livre")) {
		return true
	}
	if strings.Contains(r, "joelho") &&
		(strings.Contains(nome, "extensora") || strings.Contains(nome, "salto") || strings.Contains(nome, "profundo")) {
		return true
	}
	if strings.Contains(r, "ombro") && strings.Contains(nome, "desenvolvimento") && strings.Contains(equipamento, "barra") {
		return true
	}
	return false
}

func prescricaoPorObjetivo(objetivo string) (string, string, string) {
	o := strings.ToLower(objetivo)
	switch {
	case strings.Contains(o, "hipertrofia"):
		return "3-4", "8-12", "Falha concentrica"
	case strings.Contains(o, "emagrecimento"):
		return "3", "12-15", "Descanso curto (30s)"
	case strings.Contains(o, "forca") || strings.Contains(o, "força"):
		return "5", "4-6", "Carga alta / descanso longo"
	case strings.Contains(o, "resistencia") || strings.Contains(o, "condicionamento"):
		return "3", "15-20", "Cadencia controlada"
	default:
		return "3", "10", ""
	}
}

func appendLimit(dst []models.Exercicio, src []models.Exercicio, limit int) []models.Exercicio {
	if limit <= 0 {
		return dst
	}
	for _, item := range src {
		if limit <= 0 {
			break
		}
		dst = append(dst, item)
		limit--
	}
	return dst
}
