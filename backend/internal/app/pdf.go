package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"leticia-personal/backend/internal/models"

	"github.com/go-pdf/fpdf"
)

func (s *Server) handleFichaPDF(w http.ResponseWriter, r *http.Request, id int64) {
	ficha, err := s.getFichaCompleta(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}

	var out bytes.Buffer
	if err := renderFichaPDF(ficha, &out); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}

	filename := safeBaseName("ficha_" + ficha.Titulo)
	if filename == "" {
		filename = fmt.Sprintf("ficha_%d", id)
	}

	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`inline; filename="%s.pdf"`, filename))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(out.Bytes())
}

func (s *Server) handleAvaliacaoPDF(w http.ResponseWriter, r *http.Request, id int64) {
	avaliacao, err := s.getAvaliacao(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}

	var out bytes.Buffer
	historico, err := s.getAvaliacaoHistorico(avaliacao.CPF)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}

	if err := renderAvaliacaoPDF(avaliacao, historico, &out); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}

	filename := safeBaseName(fmt.Sprintf("avaliacao_%s_%s", avaliacao.AlunoNome, avaliacao.DataAvaliacao))
	if filename == "" {
		filename = fmt.Sprintf("avaliacao_%d", id)
	}

	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`inline; filename="%s.pdf"`, filename))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(out.Bytes())
}

func (s *Server) getAvaliacaoHistorico(cpf string) ([]models.Avaliacao, error) {
	cpf = strings.TrimSpace(cpf)
	if cpf == "" {
		return nil, nil
	}

	rows, err := s.db.Query(`
		SELECT id, COALESCE(cpf, ''), COALESCE(aluno_nome, ''), COALESCE(data_avaliacao::text, ''),
		       COALESCE(peso, 0), COALESCE(altura, 0), COALESCE(massa_gorda_percentual, 0),
		       COALESCE(massa_magra_percentual, 0), COALESCE(taxa_metabolica, 0),
		       COALESCE(idade_corporal, 0), COALESCE(anamnese, '{}'::jsonb)::text,
		       COALESCE(parq, '{}'::jsonb)::text, COALESCE(medidas, '{}'::jsonb)::text,
		       COALESCE(fotos_path, '[]'::jsonb)::text
		  FROM avaliacoes
		 WHERE cpf = $1
		 ORDER BY data_avaliacao ASC, id ASC`, cpf)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	avaliacoes := []models.Avaliacao{}
	for rows.Next() {
		avaliacao, err := scanAvaliacao(rows)
		if err != nil {
			return nil, err
		}
		avaliacoes = append(avaliacoes, avaliacao)
	}
	return avaliacoes, rows.Err()
}

func renderFichaPDF(ficha models.FichaCompleta, out io.Writer) error {
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetTitle("Ficha de Treino - "+pdfText(ficha.Titulo), false)
	pdf.SetMargins(14, 14, 14)
	pdf.SetAutoPageBreak(true, 14)
	pdf.SetFooterFunc(func() {
		pdf.SetY(-11)
		setText(pdf, reportMuted)
		pdf.SetFont("Arial", "", 7)
		pdf.CellFormat(0, 4, pdfText(fmt.Sprintf("Leticia Personal | Ficha de treino | Pagina %d", pdf.PageNo())), "", 0, "C", false, 0, "")
	})

	summary := buildFichaSummary(ficha)
	pdf.AddPage()

	drawFichaHeader(pdf, ficha, summary)

	y := pdf.GetY() + 6
	drawFichaSummaryCards(pdf, 14, y, 182, summary)
	y += 33

	drawFichaDistributionPanel(pdf, 14, y, 88, 58, summary)
	drawFichaPrescriptionPanel(pdf, 108, y, 88, 58, summary)
	y += 66

	if strings.TrimSpace(ficha.Observacoes) != "" {
		drawPanel(pdf, 14, y, 182, 26, "Observacoes do treino")
		pdf.SetXY(21, y+15)
		setText(pdf, reportInk)
		pdf.SetFont("Arial", "", 8)
		pdf.MultiCell(168, 4, pdfText(ficha.Observacoes), "", "", false)
		y += 34
	}

	drawFichaSectionHeader(pdf, 14, y, "Roteiro de execucao", "Prescricao, imagem e passo a passo de cada exercicio.")
	pdf.SetY(y + 13)

	for i, ex := range ficha.ExerciciosCompletos {
		cardH := fichaExerciseCardHeight(ex)
		if pdf.GetY()+cardH > 275 {
			pdf.AddPage()
			drawFichaPageHeader(pdf, ficha)
			pdf.SetY(28)
		}
		cardY := pdf.GetY()
		drawFichaExerciseCard(pdf, 14, cardY, 182, cardH, i+1, ex)
		pdf.SetY(cardY + cardH + 5)
	}

	return pdf.Output(out)
}

type reportColor struct {
	r int
	g int
	b int
}

type metricCard struct {
	label  string
	value  string
	detail string
	color  reportColor
}

type keyValueItem struct {
	key   string
	value string
}

type measureItem struct {
	label string
	value float64
}

type symmetryItem struct {
	label string
	right float64
	left  float64
}

type avaliacaoAnalysis struct {
	imc                 float64
	massaGordaKG        float64
	massaLivreKG        float64
	sexo                string
	idade               int
	pesoIdealMin        float64
	pesoIdealMax        float64
	gorduraIdealMin     float64
	gorduraIdealMax     float64
	cintura             float64
	quadril             float64
	rcq                 float64
	rcqLimite           float64
	previous            *models.Avaliacao
	deltaPeso           float64
	deltaGordura        float64
	deltaMassaInformada float64
	deltaTMB            float64
}

type donutSegment struct {
	label string
	value float64
	color reportColor
}

type targetBullet struct {
	label    string
	value    float64
	min      float64
	max      float64
	scaleMin float64
	scaleMax float64
	unit     string
	detail   string
	color    reportColor
}

type recommendationStep struct {
	title string
	body  string
	color reportColor
}

type fichaSummary struct {
	totalExercises int
	totalSeries    int
	totalReps      int
	groupCounts    []countItem
	typeCounts     []countItem
	equipment      []countItem
	duplicateCount int
	focus          string
}

type countItem struct {
	label string
	count int
}

var (
	reportInk       = reportColor{22, 33, 28}
	reportMuted     = reportColor{96, 112, 104}
	reportLine      = reportColor{218, 226, 221}
	reportSurface   = reportColor{248, 250, 248}
	reportPrimary   = reportColor{33, 108, 91}
	reportPrimaryDk = reportColor{21, 76, 64}
	reportGold      = reportColor{224, 174, 105}
	reportOrange    = reportColor{180, 95, 33}
	reportGreen     = reportColor{40, 146, 98}
	reportRed       = reportColor{180, 35, 24}
	reportBlue      = reportColor{57, 104, 174}
)

func renderAvaliacaoPDF(av models.Avaliacao, historico []models.Avaliacao, out io.Writer) error {
	anamnese := rawMap(av.Anamnese)
	parq := rawMap(av.PARQ)
	medidas := rawMap(av.Medidas)

	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetTitle("Avaliacao Fisica - "+pdfText(av.AlunoNome), false)
	pdf.SetMargins(14, 14, 14)
	pdf.SetAutoPageBreak(true, 16)
	pdf.SetFooterFunc(func() {
		pdf.SetY(-11)
		setText(pdf, reportMuted)
		pdf.SetFont("Arial", "", 7)
		pdf.CellFormat(0, 4, pdfText(fmt.Sprintf("Leticia Personal | Relatorio de avaliacao fisica | Pagina %d", pdf.PageNo())), "", 0, "C", false, 0, "")
	})
	pdf.AddPage()

	historico = historicoComAtual(historico, av)
	analysis := buildAvaliacaoAnalysis(av, historico, anamnese, medidas)
	drawAvaliacaoHeader(pdf, av)

	y := pdf.GetY() + 5
	drawMetricCards(pdf, []metricCard{
		{label: "Peso", value: fmt.Sprintf("%.1f kg", av.Peso), detail: deltaDetail(analysis.previous, analysis.deltaPeso, "kg"), color: reportPrimary},
		{label: "Peso ideal", value: formatRange(analysis.pesoIdealMin, analysis.pesoIdealMax, "kg"), detail: pesoIdealDetail(av.Peso, analysis), color: reportGold},
		{label: "IMC", value: fmt.Sprintf("%.1f", analysis.imc), detail: classificaIMC(analysis.imc), color: imcColor(analysis.imc)},
		{label: "Gordura", value: fmt.Sprintf("%.1f%%", av.MassaGordaPercentual), detail: fmt.Sprintf("meta %.0f-%.0f%% | %s", analysis.gorduraIdealMin, analysis.gorduraIdealMax, deltaDetail(analysis.previous, analysis.deltaGordura, "pp")), color: gorduraColorRef(av.MassaGordaPercentual, analysis)},
		{label: "Massa livre", value: fmt.Sprintf("%.1f kg", analysis.massaLivreKG), detail: "estimada pelo % de gordura", color: reportGreen},
		{label: "Massa magra inf.", value: fmt.Sprintf("%.1f%%", av.MassaMagraPercentual), detail: deltaDetail(analysis.previous, analysis.deltaMassaInformada, "pp"), color: reportPrimary},
		{label: "TMB", value: fmt.Sprintf("%.0f kcal", av.TaxaMetabolica), detail: deltaDetail(analysis.previous, analysis.deltaTMB, "kcal"), color: reportBlue},
		{label: "PAR-Q", value: parqStatus(parq), detail: "triagem de prontidao", color: parqColor(parq)},
	}, 14, y, 182)

	y += 57
	drawExecutiveAnalysisPanel(pdf, 14, y, 182, 38, av, analysis, anamnese, parq)

	y += 45
	drawModernCompositionPanel(pdf, 14, y, 88, 60, av, analysis)
	drawTargetRangesPanel(pdf, 108, y, 88, 60, av, analysis)

	y += 67
	drawHistoryPanel(pdf, 14, y, 182, 46, historico)

	pdf.AddPage()
	drawSubpageHeader(pdf, "Evolucao e medidas", "Comparativos visuais para acompanhar tendencia, composicao e simetria.")
	y = 28
	drawHistoryDashboard(pdf, 14, y, 182, 86, historico)
	y += 94
	y = drawMeasurementsPanel(pdf, 14, y, 182, medidas) + 7
	drawSymmetryPanel(pdf, 14, y, 182, 42, medidas)

	pdf.AddPage()
	drawSubpageHeader(pdf, "Analise e conduta", "Leitura profissional dos dados, seguranca e sugestao de foco para o ciclo.")
	y = 28

	contextHeight := 96.0
	drawAnamnesePanel(pdf, 14, y, 88, contextHeight, anamnese)
	drawPARQPanel(pdf, 108, y, 88, contextHeight, parq)
	y += contextHeight + 8

	drawRecommendationRoadmap(pdf, 14, y, 182, 84, av, analysis, anamnese, medidas)
	y += 92

	drawPanel(pdf, 14, y, 182, 44, "Parecer tecnico")
	sugestao := sugestaoAvaliacao(av, anamnese, medidas)
	pdf.SetXY(21, y+15)
	setText(pdf, reportInk)
	pdf.SetFont("Arial", "", 8.7)
	pdf.MultiCell(168, 4.6, pdfText(sugestao+" "+idealNarrative(av, analysis)), "", "", false)

	pdf.SetY(268)
	setText(pdf, reportMuted)
	pdf.SetFont("Arial", "", 8)
	pdf.MultiCell(0, 4, "Este relatorio e um instrumento de acompanhamento fisico e nao substitui diagnostico medico. Recomenda-se reavaliacao em aproximadamente 90 dias.", "", "C", false)

	return pdf.Output(out)
}

func drawAvaliacaoHeader(pdf *fpdf.Fpdf, av models.Avaliacao) {
	pdf.LinearGradient(0, 0, 210, 42, reportPrimaryDk.r, reportPrimaryDk.g, reportPrimaryDk.b, 18, 48, 43, 0, 0, 1, 0)
	setFill(pdf, reportGold)
	pdf.Rect(0, 0, 6, 42, "F")
	pdf.SetAlpha(0.14, "Normal")
	setFill(pdf, reportWhite())
	pdf.Polygon([]fpdf.PointType{{X: 142, Y: 0}, {X: 210, Y: 0}, {X: 210, Y: 42}, {X: 176, Y: 42}}, "F")
	pdf.SetAlpha(1, "Normal")

	pdf.SetXY(14, 11)
	pdf.SetFont("Arial", "B", 8)
	pdf.SetTextColor(220, 235, 228)
	pdf.CellFormat(0, 4, "LETICIA PERSONAL", "", 1, "", false, 0, "")
	pdf.SetX(14)
	pdf.SetFont("Arial", "B", 20)
	pdf.SetTextColor(255, 255, 255)
	pdf.CellFormat(0, 9, "Relatorio de Avaliacao Fisica", "", 1, "", false, 0, "")
	pdf.SetX(14)
	pdf.SetFont("Arial", "", 9)
	pdf.SetTextColor(220, 235, 228)
	pdf.CellFormat(0, 5, pdfText(fmt.Sprintf("Aluno: %s | painel profissional de evolucao corporal", av.AlunoNome)), "", 1, "", false, 0, "")

	pdf.SetXY(128, 12)
	pdf.SetFont("Arial", "B", 8)
	pdf.SetTextColor(220, 235, 228)
	pdf.CellFormat(68, 5, "DATA DA AVALIACAO", "", 1, "R", false, 0, "")
	pdf.SetX(128)
	pdf.SetFont("Arial", "B", 15)
	pdf.SetTextColor(255, 255, 255)
	pdf.CellFormat(68, 7, formatDateBR(av.DataAvaliacao), "", 1, "R", false, 0, "")
	pdf.SetX(128)
	pdf.SetFont("Arial", "", 8)
	pdf.SetTextColor(220, 235, 228)
	pdf.CellFormat(68, 5, pdfText("CPF: "+av.CPF), "", 1, "R", false, 0, "")

	pdf.SetY(46)
}

func drawMetricCards(pdf *fpdf.Fpdf, cards []metricCard, x, y, w float64) {
	gap := 4.0
	cardW := (w - gap*3) / 4
	cardH := 24.0
	for i, card := range cards {
		col := i % 4
		row := i / 4
		cx := x + float64(col)*(cardW+gap)
		cy := y + float64(row)*(cardH+5)
		drawMetricCard(pdf, cx, cy, cardW, cardH, card)
	}
}

func drawMetricCard(pdf *fpdf.Fpdf, x, y, w, h float64, card metricCard) {
	setFill(pdf, reportSurface)
	setDraw(pdf, reportLine)
	pdf.RoundedRect(x, y, w, h, 2.2, "1234", "DF")
	setFill(pdf, card.color)
	pdf.RoundedRect(x, y, 2.8, h, 1.4, "14", "F")

	pdf.SetXY(x+6, y+4)
	setText(pdf, reportMuted)
	pdf.SetFont("Arial", "B", 6.8)
	pdf.CellFormat(w-10, 3.5, pdfText(strings.ToUpper(card.label)), "", 1, "", false, 0, "")
	pdf.SetX(x + 6)
	setText(pdf, reportInk)
	valueSize := 14.0
	if len(card.value) > 10 {
		valueSize = 11.2
	}
	pdf.SetFont("Arial", "B", valueSize)
	pdf.CellFormat(w-10, 7, pdfText(card.value), "", 1, "", false, 0, "")
	pdf.SetX(x + 6)
	setText(pdf, reportMuted)
	pdf.SetFont("Arial", "", 6.8)
	pdf.CellFormat(w-10, 4, pdfText(card.detail), "", 1, "", false, 0, "")
}

func buildFichaSummary(ficha models.FichaCompleta) fichaSummary {
	groupMap := map[string]int{}
	typeMap := map[string]int{}
	equipmentMap := map[string]int{}
	seen := map[int64]int{}
	totalSeries := 0
	totalReps := 0

	for _, ex := range ficha.ExerciciosCompletos {
		group := cleanLabel(ex.GrupoMuscular, "Sem grupo")
		groupMap[group]++
		typeMap[cleanLabel(ex.TipoExercicio, "Nao informado")]++
		equipmentMap[cleanLabel(ex.Equipamento, "Nao informado")]++
		seen[ex.ID]++

		series := parseFirstNumber(ex.Series)
		reps := parseFirstNumber(ex.Reps)
		totalSeries += series
		if series > 0 && reps > 0 {
			totalReps += series * reps
		}
	}

	duplicates := 0
	for _, count := range seen {
		if count > 1 {
			duplicates += count - 1
		}
	}

	return fichaSummary{
		totalExercises: len(ficha.ExerciciosCompletos),
		totalSeries:    totalSeries,
		totalReps:      totalReps,
		groupCounts:    sortedCounts(groupMap),
		typeCounts:     sortedCounts(typeMap),
		equipment:      sortedCounts(equipmentMap),
		duplicateCount: duplicates,
		focus:          fichaFocus(ficha),
	}
}

func drawFichaHeader(pdf *fpdf.Fpdf, ficha models.FichaCompleta, summary fichaSummary) {
	pdf.LinearGradient(0, 0, 210, 50, reportPrimaryDk.r, reportPrimaryDk.g, reportPrimaryDk.b, 20, 54, 48, 0, 0, 1, 0)
	setFill(pdf, reportGold)
	pdf.Rect(0, 0, 6, 50, "F")
	pdf.SetAlpha(0.13, "Normal")
	setFill(pdf, reportWhite())
	pdf.Polygon([]fpdf.PointType{{X: 136, Y: 0}, {X: 210, Y: 0}, {X: 210, Y: 50}, {X: 171, Y: 50}}, "F")
	pdf.SetAlpha(1, "Normal")

	pdf.SetXY(14, 11)
	pdf.SetFont("Arial", "B", 8)
	pdf.SetTextColor(220, 235, 228)
	pdf.CellFormat(0, 4, "LETICIA PERSONAL", "", 1, "", false, 0, "")
	pdf.SetX(14)
	pdf.SetFont("Arial", "B", 21)
	pdf.SetTextColor(255, 255, 255)
	pdf.CellFormat(0, 9, "Ficha de Treino", "", 1, "", false, 0, "")
	pdf.SetX(14)
	pdf.SetFont("Arial", "", 8.5)
	pdf.SetTextColor(220, 235, 228)
	pdf.CellFormat(104, 5, pdfText(ficha.Titulo), "", 1, "", false, 0, "")
	pdf.SetX(14)
	pdf.CellFormat(104, 5, pdfText("Aluno: "+ficha.NomeAluno), "", 1, "", false, 0, "")

	pdf.SetXY(130, 12)
	pdf.SetFont("Arial", "B", 8)
	pdf.SetTextColor(220, 235, 228)
	pdf.CellFormat(66, 5, "DATA DO TREINO", "", 1, "R", false, 0, "")
	pdf.SetX(130)
	pdf.SetFont("Arial", "B", 15)
	pdf.SetTextColor(255, 255, 255)
	pdf.CellFormat(66, 7, formatDateBR(ficha.DataCriacao), "", 1, "R", false, 0, "")
	pdf.SetX(130)
	pdf.SetFont("Arial", "", 8)
	pdf.SetTextColor(220, 235, 228)
	pdf.CellFormat(66, 5, pdfText(fmt.Sprintf("%d exercicios | foco %s", summary.totalExercises, summary.focus)), "", 1, "R", false, 0, "")

	pdf.SetY(54)
}

func drawFichaPageHeader(pdf *fpdf.Fpdf, ficha models.FichaCompleta) {
	setFill(pdf, reportPrimaryDk)
	pdf.Rect(0, 0, 210, 18, "F")
	setFill(pdf, reportGold)
	pdf.Rect(0, 0, 5, 18, "F")
	pdf.SetXY(14, 5)
	setText(pdf, reportWhite())
	pdf.SetFont("Arial", "B", 11)
	pdf.CellFormat(86, 5, "Roteiro de execucao", "", 0, "", false, 0, "")
	pdf.SetXY(94, 5.8)
	pdf.SetFont("Arial", "", 7.4)
	pdf.SetTextColor(220, 235, 228)
	pdf.CellFormat(102, 4, pdfText(ficha.Titulo), "", 0, "R", false, 0, "")
}

func drawFichaSummaryCards(pdf *fpdf.Fpdf, x, y, w float64, summary fichaSummary) {
	duplicateDetail := "roteiro principal"
	if summary.duplicateCount > 0 {
		duplicateDetail = fmt.Sprintf("%d repeticao para revisar", summary.duplicateCount)
	}
	cards := []metricCard{
		{label: "Exercicios", value: fmt.Sprintf("%d", summary.totalExercises), detail: duplicateDetail, color: reportPrimary},
		{label: "Series", value: fmt.Sprintf("%d", summary.totalSeries), detail: "volume planejado", color: reportBlue},
		{label: "Repeticoes", value: fmt.Sprintf("%d", summary.totalReps), detail: "estimativa total", color: reportGreen},
		{label: "Foco", value: summary.focus, detail: primaryGroup(summary), color: reportGold},
	}
	drawMetricCards(pdf, cards, x, y, w)
}

func drawFichaDistributionPanel(pdf *fpdf.Fpdf, x, y, w, h float64, summary fichaSummary) {
	drawPanel(pdf, x, y, w, h, "Distribuicao muscular")
	if len(summary.groupCounts) == 0 {
		pdf.SetXY(x+8, y+25)
		setText(pdf, reportMuted)
		pdf.SetFont("Arial", "", 8)
		pdf.CellFormat(w-16, 5, "Nenhum exercicio cadastrado.", "", 0, "C", false, 0, "")
		return
	}

	maxCount := 1
	for _, item := range summary.groupCounts {
		if item.count > maxCount {
			maxCount = item.count
		}
	}
	rowY := y + 18
	for i, item := range summary.groupCounts {
		if i >= 5 {
			break
		}
		drawCountBar(pdf, x+8, rowY, w-16, item, maxCount, fichaGroupColor(item.label))
		rowY += 7.5
	}
}

func drawFichaPrescriptionPanel(pdf *fpdf.Fpdf, x, y, w, h float64, summary fichaSummary) {
	drawPanel(pdf, x, y, w, h, "Perfil do treino")

	segments := []donutSegment{}
	for i, item := range summary.typeCounts {
		if i >= 4 {
			break
		}
		segments = append(segments, donutSegment{label: item.label, value: float64(item.count), color: fichaPalette(i)})
	}
	if len(segments) == 0 {
		segments = append(segments, donutSegment{label: "Treino", value: 1, color: reportPrimary})
	}
	drawDonutChart(pdf, x+21, y+35, 12, segments)

	pdf.SetXY(x+8, y+31)
	setText(pdf, reportInk)
	pdf.SetFont("Arial", "B", 10)
	pdf.CellFormat(26, 5, fmt.Sprintf("%d", summary.totalExercises), "", 1, "C", false, 0, "")
	pdf.SetX(x + 8)
	setText(pdf, reportMuted)
	pdf.SetFont("Arial", "", 6.3)
	pdf.CellFormat(26, 3.2, "exercicios", "", 1, "C", false, 0, "")

	legendX := x + 42
	legendY := y + 18
	for i, item := range summary.typeCounts {
		if i >= 3 {
			break
		}
		drawMiniLegendRow(pdf, legendX, legendY+float64(i)*8, fichaPalette(i), item.label, fmt.Sprintf("%d", item.count))
	}
	if len(summary.equipment) > 0 {
		pdf.SetXY(legendX, y+45)
		setText(pdf, reportMuted)
		pdf.SetFont("Arial", "", 6.5)
		pdf.MultiCell(w-49, 3.4, pdfText("Principal equipamento: "+summary.equipment[0].label), "", "", false)
	}
}

func drawFichaSectionHeader(pdf *fpdf.Fpdf, x, y float64, title, subtitle string) {
	setText(pdf, reportPrimaryDk)
	pdf.SetFont("Arial", "B", 11)
	pdf.SetXY(x, y)
	pdf.CellFormat(80, 5, pdfText(strings.ToUpper(title)), "", 0, "", false, 0, "")
	setText(pdf, reportMuted)
	pdf.SetFont("Arial", "", 7)
	pdf.CellFormat(102, 5, pdfText(subtitle), "", 1, "R", false, 0, "")
	setDraw(pdf, reportLine)
	pdf.Line(x, y+8, x+182, y+8)
}

func drawFichaExerciseCard(pdf *fpdf.Fpdf, x, y, w, h float64, index int, ex models.FichaExercicio) {
	groupColor := fichaGroupColor(ex.GrupoMuscular)
	setFill(pdf, reportWhite())
	setDraw(pdf, reportLine)
	pdf.RoundedRect(x, y, w, h, 2.6, "1234", "DF")
	setFill(pdf, groupColor)
	pdf.RoundedRect(x, y, 4, h, 2, "14", "F")

	setFill(pdf, groupColor)
	pdf.Circle(x+15, y+12, 5.2, "F")
	setText(pdf, reportWhite())
	pdf.SetFont("Arial", "B", 8)
	pdf.SetXY(x+9.8, y+9.5)
	pdf.CellFormat(10.4, 4.2, fmt.Sprintf("%02d", index), "", 0, "C", false, 0, "")

	imageX := x + 9
	imageY := y + 21
	drawFichaExerciseImage(pdf, imageX, imageY, 35, 30, ex)

	textX := x + 50
	pdf.SetXY(textX, y+7)
	setText(pdf, reportInk)
	pdf.SetFont("Arial", "B", 11.5)
	pdf.MultiCell(w-60, 5, pdfText(ex.Nome), "", "", false)

	chipY := y + 20
	drawFichaChip(pdf, textX, chipY, 27, "Series", valueOrDash(ex.Series), reportPrimary)
	drawFichaChip(pdf, textX+31, chipY, 27, "Reps", valueOrDash(ex.Reps), reportBlue)
	drawFichaChip(pdf, textX+62, chipY, 34, "Carga", valueOrDash(ex.Carga), reportGold)
	drawFichaChip(pdf, textX+100, chipY, 32, "Nivel", valueOrDash(ex.NivelDificuldade), groupColor)

	pdf.SetXY(textX, y+31.5)
	setText(pdf, reportMuted)
	pdf.SetFont("Arial", "", 7)
	meta := fmt.Sprintf("%s | %s | %s", cleanLabel(ex.GrupoMuscular, "Grupo"), cleanLabel(ex.TipoExercicio, "Tipo"), cleanLabel(ex.Equipamento, "Equipamento"))
	pdf.CellFormat(w-60, 3.8, pdfText(meta), "", 1, "", false, 0, "")

	pdf.SetXY(textX, y+37.5)
	setText(pdf, reportPrimaryDk)
	pdf.SetFont("Arial", "B", 7)
	pdf.CellFormat(50, 4, "EXECUCAO", "", 1, "", false, 0, "")

	steps := splitInstructionSteps(ex.Instrucoes)
	stepY := y + 43.5
	for i, step := range steps {
		if i >= 4 || stepY > y+h-8 {
			break
		}
		setFill(pdf, reportSurface)
		setDraw(pdf, reportLine)
		pdf.Circle(textX+2.3, stepY+2.2, 2.3, "DF")
		setText(pdf, groupColor)
		pdf.SetFont("Arial", "B", 5.5)
		pdf.SetXY(textX, stepY+0.4)
		pdf.CellFormat(4.6, 3.3, fmt.Sprintf("%d", i+1), "", 0, "C", false, 0, "")

		pdf.SetXY(textX+7, stepY)
		setText(pdf, reportInk)
		pdf.SetFont("Arial", "", 7.1)
		pdf.MultiCell(w-62, 3.5, pdfText(step), "", "", false)
		stepY = maxFloat(pdf.GetY()+1.3, stepY+6.2)
	}

	if strings.TrimSpace(ex.Obs) != "" {
		setText(pdf, reportMuted)
		pdf.SetFont("Arial", "I", 6.8)
		pdf.SetXY(textX, y+h-8)
		pdf.CellFormat(w-60, 3.5, pdfText("Obs: "+ex.Obs), "", 0, "", false, 0, "")
	}
}

func drawFichaExerciseImage(pdf *fpdf.Fpdf, x, y, w, h float64, ex models.FichaExercicio) {
	setFill(pdf, reportSurface)
	setDraw(pdf, reportLine)
	pdf.RoundedRect(x, y, w, h, 2, "1234", "DF")
	if path, ok := resolveMediaPath(ex.ImagemPath); ok {
		pdf.Image(path, x+1, y+1, w-2, h-2, false, "", 0, "")
		return
	}
	setText(pdf, reportMuted)
	pdf.SetFont("Arial", "", 7)
	pdf.SetXY(x, y+h/2-2)
	pdf.CellFormat(w, 4, "Sem foto", "", 0, "C", false, 0, "")
}

func drawFichaChip(pdf *fpdf.Fpdf, x, y, w float64, label, value string, color reportColor) {
	setFill(pdf, reportSurface)
	setDraw(pdf, reportLine)
	pdf.RoundedRect(x, y, w, 8.5, 1.8, "1234", "DF")
	setFill(pdf, color)
	pdf.RoundedRect(x, y, 2, 8.5, 1, "14", "F")
	pdf.SetXY(x+4, y+1)
	setText(pdf, reportMuted)
	pdf.SetFont("Arial", "B", 4.9)
	pdf.CellFormat(w-6, 2.6, pdfText(strings.ToUpper(label)), "", 1, "", false, 0, "")
	pdf.SetX(x + 4)
	setText(pdf, reportInk)
	pdf.SetFont("Arial", "B", 6.7)
	pdf.CellFormat(w-6, 3.4, pdfText(value), "", 1, "", false, 0, "")
}

func drawCountBar(pdf *fpdf.Fpdf, x, y, w float64, item countItem, maxCount int, color reportColor) {
	labelW := 35.0
	valueW := 10.0
	barX := x + labelW + 2
	barW := w - labelW - valueW - 4
	setText(pdf, reportInk)
	pdf.SetFont("Arial", "", 6.6)
	pdf.SetXY(x, y)
	pdf.CellFormat(labelW, 3.5, pdfText(item.label), "", 0, "", false, 0, "")
	setFill(pdf, reportLine)
	pdf.RoundedRect(barX, y+0.8, barW, 3.2, 1.2, "1234", "F")
	setFill(pdf, color)
	pdf.RoundedRect(barX, y+0.8, barW*float64(item.count)/float64(maxCount), 3.2, 1.2, "1234", "F")
	setText(pdf, reportMuted)
	pdf.SetFont("Arial", "B", 6.2)
	pdf.SetXY(barX+barW+2, y)
	pdf.CellFormat(valueW, 3.5, fmt.Sprintf("%d", item.count), "", 0, "R", false, 0, "")
}

func fichaExerciseCardHeight(ex models.FichaExercicio) float64 {
	steps := len(splitInstructionSteps(ex.Instrucoes))
	if steps == 0 {
		steps = 1
	}
	if steps > 4 {
		steps = 4
	}
	h := 47.0 + float64(steps)*7.3
	if strings.TrimSpace(ex.Obs) != "" {
		h += 7
	}
	if h < 66 {
		h = 66
	}
	return h
}

func splitInstructionSteps(text string) []string {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	parts := []string{}
	current := strings.Builder{}
	runes := []rune(text)
	for i := 0; i < len(runes); i++ {
		if i+2 < len(runes) && runes[i] >= '1' && runes[i] <= '9' && runes[i+1] == '.' && runes[i+2] == ' ' {
			if strings.TrimSpace(current.String()) != "" {
				parts = append(parts, strings.TrimSpace(current.String()))
				current.Reset()
			}
			i += 2
			continue
		}
		current.WriteRune(runes[i])
	}
	if strings.TrimSpace(current.String()) != "" {
		parts = append(parts, strings.TrimSpace(current.String()))
	}
	if len(parts) == 0 {
		return []string{text}
	}
	return parts
}

func parseFirstNumber(value string) int {
	current := strings.Builder{}
	for _, r := range value {
		if r >= '0' && r <= '9' {
			current.WriteRune(r)
			continue
		}
		if current.Len() > 0 {
			break
		}
	}
	if current.Len() == 0 {
		return 0
	}
	number, err := strconv.Atoi(current.String())
	if err != nil {
		return 0
	}
	return number
}

func sortedCounts(values map[string]int) []countItem {
	items := make([]countItem, 0, len(values))
	for label, count := range values {
		items = append(items, countItem{label: label, count: count})
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].count == items[j].count {
			return items[i].label < items[j].label
		}
		return items[i].count > items[j].count
	})
	return items
}

func fichaFocus(ficha models.FichaCompleta) string {
	title := normalizeText(ficha.Titulo)
	switch {
	case strings.Contains(title, "push"):
		return "Push"
	case strings.Contains(title, "pull"):
		return "Pull"
	case strings.Contains(title, "perna") || strings.Contains(title, "legs"):
		return "Pernas"
	case strings.Contains(title, "hipertrofia"):
		return "Hipertrofia"
	case strings.Contains(title, "forca"):
		return "Forca"
	case strings.Contains(title, "emagrec"):
		return "Metabolico"
	default:
		if len(ficha.ExerciciosCompletos) > 0 {
			return cleanLabel(ficha.ExerciciosCompletos[0].GrupoMuscular, "Treino")
		}
		return "Treino"
	}
}

func primaryGroup(summary fichaSummary) string {
	if len(summary.groupCounts) == 0 {
		return "sem grupo principal"
	}
	return fmt.Sprintf("principal: %s", summary.groupCounts[0].label)
}

func fichaGroupColor(group string) reportColor {
	group = normalizeText(group)
	switch {
	case strings.Contains(group, "costas"):
		return reportPrimary
	case strings.Contains(group, "bice"):
		return reportBlue
	case strings.Contains(group, "trice"):
		return reportOrange
	case strings.Contains(group, "abd"):
		return reportGold
	case strings.Contains(group, "perna") || strings.Contains(group, "glute") || strings.Contains(group, "panturrilha"):
		return reportGreen
	case strings.Contains(group, "peitoral"):
		return reportRed
	default:
		return reportPrimaryDk
	}
}

func fichaPalette(index int) reportColor {
	palette := []reportColor{reportPrimary, reportBlue, reportGold, reportOrange, reportGreen, reportRed}
	return palette[index%len(palette)]
}

func valueOrDash(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "-"
	}
	return value
}

func cleanLabel(value, fallback string) string {
	value = strings.TrimSpace(value)
	if value == "" || value == "<nil>" {
		return fallback
	}
	return value
}

func buildAvaliacaoAnalysis(av models.Avaliacao, historico []models.Avaliacao, anamnese map[string]any, medidas map[string]any) avaliacaoAnalysis {
	imc := 0.0
	if av.Peso > 0 && av.Altura > 0 {
		imc = av.Peso / math.Pow(av.Altura, 2)
	}

	sexo := detectSexo(anamnese)
	gorduraMin, gorduraMax := gorduraRangeBySexo(sexo)
	pesoMin, pesoMax := idealWeightRange(av.Altura)
	cintura := measureByKeys(medidas, "cintura")
	quadril := measureByKeys(medidas, "quadril")
	rcq := 0.0
	if cintura > 0 && quadril > 0 {
		rcq = cintura / quadril
	}

	analysis := avaliacaoAnalysis{
		imc:             imc,
		massaGordaKG:    av.Peso * av.MassaGordaPercentual / 100,
		massaLivreKG:    math.Max(0, av.Peso-(av.Peso*av.MassaGordaPercentual/100)),
		sexo:            sexo,
		idade:           idadeNaData(stringValue(anamnese, "nascimento"), av.DataAvaliacao),
		pesoIdealMin:    pesoMin,
		pesoIdealMax:    pesoMax,
		gorduraIdealMin: gorduraMin,
		gorduraIdealMax: gorduraMax,
		cintura:         cintura,
		quadril:         quadril,
		rcq:             rcq,
		rcqLimite:       rcqLimiteBySexo(sexo),
		previous:        previousAvaliacao(historico, av),
	}

	if analysis.previous != nil {
		analysis.deltaPeso = av.Peso - analysis.previous.Peso
		analysis.deltaGordura = av.MassaGordaPercentual - analysis.previous.MassaGordaPercentual
		analysis.deltaMassaInformada = av.MassaMagraPercentual - analysis.previous.MassaMagraPercentual
		analysis.deltaTMB = av.TaxaMetabolica - analysis.previous.TaxaMetabolica
	}

	return analysis
}

func drawExecutiveAnalysisPanel(pdf *fpdf.Fpdf, x, y, w, h float64, av models.Avaliacao, analysis avaliacaoAnalysis, anamnese map[string]any, parq map[string]any) {
	drawPanel(pdf, x, y, w, h, "Analise profissional")

	priorityTitle, priorityText, priorityColor := avaliacaoPriority(av, analysis, parq)
	idealText := idealNarrative(av, analysis)
	comparisonText := comparisonNarrative(analysis)

	cardW := (w - 28) / 3
	drawInsightBlock(pdf, x+7, y+17, cardW, h-22, priorityTitle, priorityText, priorityColor)
	drawInsightBlock(pdf, x+14+cardW, y+17, cardW, h-22, "Ideal do paciente", idealText, reportPrimary)
	drawInsightBlock(pdf, x+21+cardW*2, y+17, cardW, h-22, "Comparativo", comparisonText, reportBlue)
}

func drawInsightBlock(pdf *fpdf.Fpdf, x, y, w, h float64, title, body string, color reportColor) {
	setFill(pdf, reportWhite())
	setDraw(pdf, reportLine)
	pdf.RoundedRect(x, y, w, h, 2, "1234", "DF")
	setFill(pdf, color)
	pdf.RoundedRect(x, y, 2.5, h, 1.2, "14", "F")
	pdf.SetXY(x+5.5, y+3)
	setText(pdf, color)
	pdf.SetFont("Arial", "B", 6.7)
	pdf.CellFormat(w-8, 3.5, pdfText(strings.ToUpper(title)), "", 1, "", false, 0, "")
	pdf.SetXY(x+5.5, y+8)
	setText(pdf, reportInk)
	pdf.SetFont("Arial", "", 7.2)
	pdf.MultiCell(w-8, 3.7, pdfText(body), "", "", false)
}

func drawModernCompositionPanel(pdf *fpdf.Fpdf, x, y, w, h float64, av models.Avaliacao, analysis avaliacaoAnalysis) {
	drawPanel(pdf, x, y, w, h, "Composicao corporal")

	fat := clamp(av.MassaGordaPercentual, 0, 100)
	free := clamp(100-fat, 0, 100)
	drawDonutChart(pdf, x+23, y+35, 13, []donutSegment{
		{label: "Gordura", value: fat, color: reportOrange},
		{label: "Massa livre", value: free, color: reportGreen},
	})

	pdf.SetXY(x+9, y+31)
	setText(pdf, reportInk)
	pdf.SetFont("Arial", "B", 11)
	pdf.CellFormat(28, 5, fmt.Sprintf("%.1f%%", fat), "", 1, "C", false, 0, "")
	pdf.SetX(x + 9)
	setText(pdf, reportMuted)
	pdf.SetFont("Arial", "", 6.5)
	pdf.CellFormat(28, 3.5, "gordura", "", 1, "C", false, 0, "")

	textX := x + 43
	pdf.SetXY(textX, y+18)
	drawMiniLegendRow(pdf, textX, y+18, reportOrange, "Massa gorda", fmt.Sprintf("%.1f kg", analysis.massaGordaKG))
	drawMiniLegendRow(pdf, textX, y+27, reportGreen, "Massa livre", fmt.Sprintf("%.1f kg", analysis.massaLivreKG))
	drawMiniLegendRow(pdf, textX, y+36, reportGold, "Meta gordura", fmt.Sprintf("%.0f-%.0f%%", analysis.gorduraIdealMin, analysis.gorduraIdealMax))

	pdf.SetXY(textX, y+47)
	setText(pdf, reportMuted)
	pdf.SetFont("Arial", "", 6.7)
	pdf.MultiCell(w-50, 3.4, pdfText(bodyFatAction(av, analysis)), "", "", false)
}

func drawTargetRangesPanel(pdf *fpdf.Fpdf, x, y, w, h float64, av models.Avaliacao, analysis avaliacaoAnalysis) {
	drawPanel(pdf, x, y, w, h, "Metas e faixas de referencia")
	rcqLabel := "RCQ"
	rcqValue := analysis.rcq
	rcqMax := analysis.rcqLimite
	rcqScaleMax := 1.15
	if rcqValue <= 0 {
		rcqLabel = "Cintura"
		rcqValue = analysis.cintura
		rcqMax = cinturaLimitBySexo(analysis.sexo)
		rcqScaleMax = math.Max(rcqMax*1.25, rcqValue*1.15)
	}

	bullets := []targetBullet{
		{label: "Peso", value: av.Peso, min: analysis.pesoIdealMin, max: analysis.pesoIdealMax, scaleMin: math.Max(0, analysis.pesoIdealMin-12), scaleMax: analysis.pesoIdealMax + 18, unit: "kg", detail: "IMC 18.5-24.9", color: reportPrimary},
		{label: "IMC", value: analysis.imc, min: 18.5, max: 24.9, scaleMin: 15, scaleMax: 35, unit: "", detail: classificaIMC(analysis.imc), color: imcColor(analysis.imc)},
		{label: "Gordura", value: av.MassaGordaPercentual, min: analysis.gorduraIdealMin, max: analysis.gorduraIdealMax, scaleMin: 5, scaleMax: 42, unit: "%", detail: "faixa por sexo", color: gorduraColorRef(av.MassaGordaPercentual, analysis)},
		{label: rcqLabel, value: rcqValue, min: 0, max: rcqMax, scaleMin: 0, scaleMax: rcqScaleMax, unit: "", detail: "risco cintura/quadril", color: rcqColor(rcqValue, rcqMax)},
	}

	rowY := y + 17
	for _, bullet := range bullets {
		drawBulletChart(pdf, x+8, rowY, w-16, bullet)
		rowY += 10.3
	}
}

func drawHistoryDashboard(pdf *fpdf.Fpdf, x, y, w, h float64, historico []models.Avaliacao) {
	drawPanel(pdf, x, y, w, h, "Painel comparativo")
	if len(historico) < 2 {
		pdf.SetXY(x+8, y+30)
		setText(pdf, reportMuted)
		pdf.SetFont("Arial", "", 8)
		pdf.MultiCell(w-16, 4.5, "Cadastre novas avaliacoes para liberar comparacoes de tendencia.", "", "C", false)
		return
	}

	labels, pesos, gorduras, tmbs := historySeries(historico)
	chartW := (w - 34) / 3
	drawLineChart(pdf, x+9, y+20, chartW, h-30, "Peso (kg)", labels, pesos, reportPrimary)
	drawBarChart(pdf, x+17+chartW, y+20, chartW, h-30, "Gordura (%)", labels, gorduras, reportOrange)
	drawLineChart(pdf, x+25+chartW*2, y+20, chartW, h-30, "TMB (kcal)", labels, tmbs, reportBlue)
}

func drawSymmetryPanel(pdf *fpdf.Fpdf, x, y, w, h float64, medidas map[string]any) {
	drawPanel(pdf, x, y, w, h, "Simetria de membros")
	items := symmetryItems(medidas)
	if len(items) == 0 {
		pdf.SetXY(x+8, y+19)
		setText(pdf, reportMuted)
		pdf.SetFont("Arial", "", 8)
		pdf.CellFormat(w-16, 5, "Sem medidas laterais suficientes para comparar direita e esquerda.", "", 0, "C", false, 0, "")
		return
	}

	maxValue := 1.0
	for _, item := range items {
		maxValue = math.Max(maxValue, math.Max(item.right, item.left))
	}

	barAreaX := x + 12
	barAreaY := y + 20
	groupW := (w - 24) / float64(len(items))
	for i, item := range items {
		gx := barAreaX + float64(i)*groupW
		barMaxH := h - 30
		rightH := barMaxH * item.right / maxValue
		leftH := barMaxH * item.left / maxValue

		setFill(pdf, reportPrimary)
		pdf.Rect(gx+groupW*0.25, barAreaY+barMaxH-rightH, groupW*0.18, rightH, "F")
		setFill(pdf, reportGold)
		pdf.Rect(gx+groupW*0.48, barAreaY+barMaxH-leftH, groupW*0.18, leftH, "F")

		setText(pdf, reportMuted)
		pdf.SetFont("Arial", "", 5.8)
		pdf.SetXY(gx, barAreaY+barMaxH+1.5)
		pdf.CellFormat(groupW, 3, pdfText(item.label), "", 0, "C", false, 0, "")
	}

	drawMiniLegendRow(pdf, x+w-54, y+6, reportPrimary, "Direita", "")
	drawMiniLegendRow(pdf, x+w-28, y+6, reportGold, "Esquerda", "")
}

func drawRecommendationRoadmap(pdf *fpdf.Fpdf, x, y, w, h float64, av models.Avaliacao, analysis avaliacaoAnalysis, anamnese map[string]any, medidas map[string]any) {
	drawPanel(pdf, x, y, w, h, "Plano recomendado para 90 dias")
	steps := recommendationSteps(av, analysis, anamnese, medidas)
	stepW := (w - 28) / 3
	for i, step := range steps {
		sx := x + 7 + float64(i)*(stepW+7)
		sy := y + 18
		setFill(pdf, reportWhite())
		setDraw(pdf, reportLine)
		pdf.RoundedRect(sx, sy, stepW, h-25, 2, "1234", "DF")
		setFill(pdf, step.color)
		pdf.Circle(sx+7, sy+7, 4.2, "F")
		setText(pdf, reportWhite())
		pdf.SetFont("Arial", "B", 7)
		pdf.SetXY(sx+3, sy+4.2)
		pdf.CellFormat(8, 4, fmt.Sprintf("%d", i+1), "", 0, "C", false, 0, "")

		pdf.SetXY(sx+14, sy+4)
		setText(pdf, step.color)
		pdf.SetFont("Arial", "B", 7)
		pdf.CellFormat(stepW-18, 4, pdfText(strings.ToUpper(step.title)), "", 1, "", false, 0, "")
		pdf.SetXY(sx+7, sy+15)
		setText(pdf, reportInk)
		pdf.SetFont("Arial", "", 7.5)
		pdf.MultiCell(stepW-14, 4, pdfText(step.body), "", "", false)
	}
}

func drawSubpageHeader(pdf *fpdf.Fpdf, title, subtitle string) {
	setFill(pdf, reportPrimaryDk)
	pdf.Rect(0, 0, 210, 18, "F")
	setFill(pdf, reportGold)
	pdf.Rect(0, 0, 5, 18, "F")
	pdf.SetXY(14, 5)
	setText(pdf, reportWhite())
	pdf.SetFont("Arial", "B", 12)
	pdf.CellFormat(70, 5, pdfText(title), "", 0, "", false, 0, "")
	pdf.SetXY(82, 5.8)
	pdf.SetFont("Arial", "", 7.4)
	pdf.SetTextColor(220, 235, 228)
	pdf.CellFormat(114, 4, pdfText(subtitle), "", 0, "R", false, 0, "")
}

func drawDonutChart(pdf *fpdf.Fpdf, cx, cy, r float64, segments []donutSegment) {
	total := 0.0
	for _, segment := range segments {
		if segment.value > 0 {
			total += segment.value
		}
	}
	if total <= 0 {
		total = 1
	}

	pdf.SetLineCapStyle("round")
	pdf.SetLineWidth(5.5)
	setDraw(pdf, reportLine)
	pdf.Arc(cx, cy, r, r, 0, 0, 359.8, "D")

	start := -90.0
	for _, segment := range segments {
		if segment.value <= 0 {
			continue
		}
		span := 360 * segment.value / total
		end := start + span
		setDraw(pdf, segment.color)
		pdf.Arc(cx, cy, r, r, 0, start, end-2, "D")
		start = end
	}
	pdf.SetLineCapStyle("")
	pdf.SetLineWidth(0.2)
}

func drawBulletChart(pdf *fpdf.Fpdf, x, y, w float64, bullet targetBullet) {
	labelW := 22.0
	valueW := 20.0
	barX := x + labelW + 2
	barW := w - labelW - valueW - 5
	barH := 4.2

	setText(pdf, reportInk)
	pdf.SetFont("Arial", "B", 6.9)
	pdf.SetXY(x, y)
	pdf.CellFormat(labelW, 3.5, pdfText(bullet.label), "", 0, "", false, 0, "")

	setFill(pdf, reportLine)
	pdf.RoundedRect(barX, y+0.5, barW, barH, 1.2, "1234", "F")

	scaleMin := bullet.scaleMin
	scaleMax := bullet.scaleMax
	if scaleMax <= scaleMin {
		scaleMax = scaleMin + 1
	}
	targetX := barX + clamp((bullet.min-scaleMin)/(scaleMax-scaleMin), 0, 1)*barW
	targetW := clamp((bullet.max-bullet.min)/(scaleMax-scaleMin), 0, 1) * barW
	if targetW < 1.5 {
		targetW = 1.5
	}
	setFill(pdf, reportGreen)
	pdf.RoundedRect(targetX, y+0.5, targetW, barH, 1.2, "1234", "F")

	if bullet.value > 0 {
		marker := barX + clamp((bullet.value-scaleMin)/(scaleMax-scaleMin), 0, 1)*barW
		setDraw(pdf, bullet.color)
		pdf.SetLineWidth(0.8)
		pdf.Line(marker, y-0.6, marker, y+6.0)
		pdf.SetLineWidth(0.2)
	}

	setText(pdf, reportInk)
	pdf.SetFont("Arial", "B", 6.7)
	pdf.SetXY(barX+barW+3, y)
	pdf.CellFormat(valueW, 3.5, pdfText(formatMetricValue(bullet.value, bullet.unit, bullet.label)), "", 1, "R", false, 0, "")
	setText(pdf, reportMuted)
	pdf.SetFont("Arial", "", 5.7)
	pdf.SetXY(barX, y+5.1)
	pdf.CellFormat(barW, 3, pdfText(bullet.detail), "", 0, "C", false, 0, "")
}

func drawBarChart(pdf *fpdf.Fpdf, x, y, w, h float64, title string, labels []string, values []float64, color reportColor) {
	pdf.SetXY(x, y-4)
	setText(pdf, reportMuted)
	pdf.SetFont("Arial", "B", 7)
	pdf.CellFormat(w, 4, pdfText(title), "", 1, "", false, 0, "")

	plotY := y + 3
	plotH := h - 11
	minV, maxV := minMax(values)
	if minV > 0 {
		minV = math.Max(0, minV-(maxV-minV)*0.15)
	}
	if math.Abs(maxV-minV) < 0.01 {
		maxV += 1
	}
	setDraw(pdf, reportLine)
	pdf.Line(x, plotY+plotH, x+w, plotY+plotH)
	for i := 1; i <= 2; i++ {
		yy := plotY + plotH*float64(i)/3
		pdf.Line(x, yy, x+w, yy)
	}

	count := maxInt(1, len(values))
	gap := 1.4
	barW := (w - gap*float64(count-1)) / float64(count)
	if barW > 8 {
		barW = 8
	}
	totalW := float64(count)*barW + float64(count-1)*gap
	startX := x + (w-totalW)/2
	for i, value := range values {
		bh := plotH * (value - minV) / (maxV - minV)
		if bh < 0 {
			bh = 0
		}
		bx := startX + float64(i)*(barW+gap)
		setFill(pdf, color)
		pdf.Rect(bx, plotY+plotH-bh, barW, bh, "F")
	}

	setText(pdf, reportMuted)
	pdf.SetFont("Arial", "", 6.3)
	pdf.SetXY(x, plotY+plotH+1.8)
	pdf.CellFormat(w/2, 3, pdfText(labels[0]), "", 0, "L", false, 0, "")
	pdf.CellFormat(w/2, 3, pdfText(labels[len(labels)-1]), "", 1, "R", false, 0, "")
	pdf.SetXY(x, plotY-1)
	pdf.CellFormat(w, 3, fmt.Sprintf("%.1f -> %.1f", values[0], values[len(values)-1]), "", 0, "R", false, 0, "")
}

func drawMiniLegendRow(pdf *fpdf.Fpdf, x, y float64, color reportColor, label, value string) {
	setFill(pdf, color)
	pdf.Circle(x+1.4, y+1.7, 1.4, "F")
	pdf.SetXY(x+5, y)
	setText(pdf, reportMuted)
	pdf.SetFont("Arial", "", 6.5)
	text := label
	if strings.TrimSpace(value) != "" {
		text += " " + value
	}
	pdf.CellFormat(40, 3.5, pdfText(text), "", 0, "", false, 0, "")
}

func historySeries(historico []models.Avaliacao) ([]string, []float64, []float64, []float64) {
	labels := make([]string, 0, len(historico))
	pesos := make([]float64, 0, len(historico))
	gorduras := make([]float64, 0, len(historico))
	tmbs := make([]float64, 0, len(historico))
	for _, item := range historico {
		labels = append(labels, shortDate(item.DataAvaliacao))
		pesos = append(pesos, item.Peso)
		gorduras = append(gorduras, item.MassaGordaPercentual)
		tmbs = append(tmbs, item.TaxaMetabolica)
	}
	return labels, pesos, gorduras, tmbs
}

func previousAvaliacao(historico []models.Avaliacao, atual models.Avaliacao) *models.Avaliacao {
	if len(historico) < 2 {
		return nil
	}
	sorted := append([]models.Avaliacao{}, historico...)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].DataAvaliacao == sorted[j].DataAvaliacao {
			return sorted[i].ID < sorted[j].ID
		}
		return sorted[i].DataAvaliacao < sorted[j].DataAvaliacao
	})
	for i, item := range sorted {
		if item.ID == atual.ID {
			if i == 0 {
				return nil
			}
			prev := sorted[i-1]
			return &prev
		}
	}
	for i := len(sorted) - 1; i >= 0; i-- {
		item := sorted[i]
		if item.DataAvaliacao <= atual.DataAvaliacao && item.ID != atual.ID {
			prev := item
			return &prev
		}
	}
	return nil
}

func idealWeightRange(altura float64) (float64, float64) {
	if altura <= 0 {
		return 0, 0
	}
	return 18.5 * altura * altura, 24.9 * altura * altura
}

func gorduraRangeBySexo(sexo string) (float64, float64) {
	normalized := normalizeText(sexo)
	if strings.Contains(normalized, "femin") || strings.Contains(normalized, "mulher") {
		return 20, 30
	}
	if strings.Contains(normalized, "masc") || strings.Contains(normalized, "homem") {
		return 12, 22
	}
	return 18, 28
}

func rcqLimiteBySexo(sexo string) float64 {
	normalized := normalizeText(sexo)
	if strings.Contains(normalized, "femin") || strings.Contains(normalized, "mulher") {
		return 0.85
	}
	return 0.90
}

func cinturaLimitBySexo(sexo string) float64 {
	normalized := normalizeText(sexo)
	if strings.Contains(normalized, "femin") || strings.Contains(normalized, "mulher") {
		return 80
	}
	return 94
}

func detectSexo(anamnese map[string]any) string {
	for _, key := range []string{"sexo", "genero", "gênero"} {
		if value := strings.TrimSpace(stringValue(anamnese, key)); value != "" {
			return value
		}
	}
	return ""
}

func idadeNaData(nascimento, dataAvaliacao string) int {
	birth, okBirth := parseDate(nascimento)
	ref, okRef := parseDate(dataAvaliacao)
	if !okBirth || !okRef {
		return 0
	}
	age := ref.Year() - birth.Year()
	if ref.YearDay() < birth.YearDay() {
		age--
	}
	if age < 0 {
		return 0
	}
	return age
}

func parseDate(value string) (time.Time, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Time{}, false
	}
	for _, layout := range []string{"2006-01-02", "02/01/2006"} {
		parsed, err := time.Parse(layout, value)
		if err == nil {
			return parsed, true
		}
	}
	return time.Time{}, false
}

func deltaDetail(previous *models.Avaliacao, delta float64, unit string) string {
	if previous == nil {
		return "primeira avaliacao"
	}
	if math.Abs(delta) < 0.05 {
		return "estavel vs anterior"
	}
	sign := "+"
	if delta < 0 {
		sign = ""
	}
	return fmt.Sprintf("%s%.1f %s vs anterior", sign, delta, unit)
}

func formatRange(minValue, maxValue float64, unit string) string {
	if minValue <= 0 || maxValue <= 0 {
		return "-"
	}
	return fmt.Sprintf("%.1f-%.1f %s", minValue, maxValue, unit)
}

func formatMetricValue(value float64, unit string, label string) string {
	if value <= 0 {
		return "-"
	}
	if label == "RCQ" {
		return fmt.Sprintf("%.2f", value)
	}
	if unit == "" {
		return fmt.Sprintf("%.1f", value)
	}
	return fmt.Sprintf("%.1f%s", value, unit)
}

func pesoIdealDetail(peso float64, analysis avaliacaoAnalysis) string {
	if analysis.pesoIdealMin <= 0 || analysis.pesoIdealMax <= 0 || peso <= 0 {
		return "sem altura suficiente"
	}
	if peso < analysis.pesoIdealMin {
		return fmt.Sprintf("%.1f kg abaixo da faixa", analysis.pesoIdealMin-peso)
	}
	if peso > analysis.pesoIdealMax {
		return fmt.Sprintf("%.1f kg acima da faixa", peso-analysis.pesoIdealMax)
	}
	return "dentro da faixa de referencia"
}

func idealNarrative(av models.Avaliacao, analysis avaliacaoAnalysis) string {
	parts := []string{}
	if analysis.pesoIdealMin > 0 {
		parts = append(parts, fmt.Sprintf("peso entre %.1f e %.1f kg", analysis.pesoIdealMin, analysis.pesoIdealMax))
	}
	if analysis.gorduraIdealMin > 0 {
		parts = append(parts, fmt.Sprintf("gordura entre %.0f%% e %.0f%%", analysis.gorduraIdealMin, analysis.gorduraIdealMax))
	}
	if analysis.rcq > 0 {
		parts = append(parts, fmt.Sprintf("RCQ abaixo de %.2f", analysis.rcqLimite))
	}
	if len(parts) == 0 {
		return "Cadastrar altura, sexo e medidas melhora a precisao das metas."
	}
	return "Faixa inicial sugerida: " + strings.Join(parts, "; ") + "."
}

func bodyFatAction(av models.Avaliacao, analysis avaliacaoAnalysis) string {
	if av.MassaGordaPercentual <= 0 {
		return "Sem percentual de gordura suficiente para estimar meta."
	}
	if av.MassaGordaPercentual > analysis.gorduraIdealMax {
		excess := av.Peso * (av.MassaGordaPercentual - analysis.gorduraIdealMax) / 100
		return fmt.Sprintf("Para entrar na faixa, reduzir aproximadamente %.1f kg de gordura mantendo massa livre.", math.Max(0, excess))
	}
	if av.MassaGordaPercentual < analysis.gorduraIdealMin {
		return "Gordura abaixo da faixa: priorizar manutencao de energia, forca e recuperacao."
	}
	return "Dentro da faixa: objetivo principal passa a ser qualidade de massa e performance."
}

func comparisonNarrative(analysis avaliacaoAnalysis) string {
	if analysis.previous == nil {
		return "Sem avaliacao anterior para comparar. Esta pagina vira a linha de base."
	}
	return fmt.Sprintf(
		"Desde %s: peso %s, gordura %s e TMB %s.",
		formatDateBR(analysis.previous.DataAvaliacao),
		signedValue(analysis.deltaPeso, "kg"),
		signedValue(analysis.deltaGordura, "pp"),
		signedValue(analysis.deltaTMB, "kcal"),
	)
}

func avaliacaoPriority(av models.Avaliacao, analysis avaliacaoAnalysis, parq map[string]any) (string, string, reportColor) {
	if parqStatus(parq) == "Revisar" {
		return "Seguranca", "PAR-Q indica revisao antes de intensificar o treino.", reportRed
	}
	if analysis.imc >= 30 || av.MassaGordaPercentual > analysis.gorduraIdealMax+5 || (analysis.rcq > 0 && analysis.rcq > analysis.rcqLimite) {
		return "Prioridade alta", "Foco em reducao de gordura, controle de cintura e progressao cardiorrespiratoria.", reportOrange
	}
	if av.MassaGordaPercentual > analysis.gorduraIdealMax || analysis.imc >= 25 {
		return "Ajuste principal", "Foco em composicao corporal: manter forca e reduzir gordura gradualmente.", reportGold
	}
	return "Boa base", "Manter progressao, revisar cargas e acompanhar medidas a cada ciclo.", reportGreen
}

func recommendationSteps(av models.Avaliacao, analysis avaliacaoAnalysis, anamnese map[string]any, medidas map[string]any) []recommendationStep {
	_ = medidas
	objetivos := normalizeText(joinAny(anamnese["objetivos"]))
	first := "Construir rotina com treino resistido, tecnica limpa e progressao semanal de carga ou repeticoes."
	if strings.Contains(objetivos, "hipertrofia") {
		first = "Priorizar hipertrofia com progressao de carga, volume por grupamento e recuperacao monitorada."
	}

	second := "Adicionar cardio leve a moderado conforme tolerancia e manter gasto calorico consistente."
	if av.MassaGordaPercentual > analysis.gorduraIdealMax {
		second = "Criar deficit progressivo com treino de forca, cardio e controle de pausas para reduzir gordura sem perder massa livre."
	}

	third := "Reavaliar em 60 a 90 dias, comparando peso, gordura, cintura, RCQ e medidas laterais."
	if analysis.previous != nil {
		third = "Usar a tendencia das avaliacoes para ajustar treino: se peso estabilizar e gordura cair, manter a estrategia."
	}

	return []recommendationStep{
		{title: "Treino", body: first, color: reportPrimary},
		{title: "Composicao", body: second, color: reportOrange},
		{title: "Controle", body: third, color: reportBlue},
	}
}

func signedValue(value float64, unit string) string {
	if math.Abs(value) < 0.05 {
		return "estavel"
	}
	sign := "+"
	if value < 0 {
		sign = ""
	}
	return fmt.Sprintf("%s%.1f %s", sign, value, unit)
}

func gorduraColorRef(percentual float64, analysis avaliacaoAnalysis) reportColor {
	if percentual <= 0 {
		return reportMuted
	}
	if percentual >= analysis.gorduraIdealMin && percentual <= analysis.gorduraIdealMax {
		return reportGreen
	}
	if percentual < analysis.gorduraIdealMin || percentual <= analysis.gorduraIdealMax+6 {
		return reportGold
	}
	return reportRed
}

func rcqColor(value, limit float64) reportColor {
	if value <= 0 || limit <= 0 {
		return reportMuted
	}
	if value <= limit {
		return reportGreen
	}
	if value <= limit*1.07 {
		return reportGold
	}
	return reportRed
}

func measureByKeys(medidas map[string]any, keys ...string) float64 {
	for _, key := range keys {
		if value, ok := measureNumber(medidas[key]); ok && value > 0 {
			return value
		}
	}
	if tronco, ok := medidas["tronco"].(map[string]any); ok {
		for _, key := range keys {
			if value, ok := measureNumber(tronco[key]); ok && value > 0 {
				return value
			}
		}
	}
	return 0
}

func sideMeasure(medidas map[string]any, side string, keys ...string) float64 {
	if membros, ok := medidas["membros"].(map[string]any); ok {
		if sideMap, ok := membros[side].(map[string]any); ok {
			for _, key := range keys {
				if value, ok := measureNumber(sideMap[key]); ok && value > 0 {
					return value
				}
			}
		}
	}
	suffix := "_d"
	if side == "esq" {
		suffix = "_e"
	}
	for _, key := range keys {
		for _, candidate := range []string{key + suffix, strings.ReplaceAll(key, "_", "") + suffix} {
			if value, ok := measureNumber(medidas[candidate]); ok && value > 0 {
				return value
			}
		}
	}
	return 0
}

func symmetryItems(medidas map[string]any) []symmetryItem {
	candidates := []struct {
		label string
		keys  []string
	}{
		{"Braco R", []string{"braco_r", "braco_rel"}},
		{"Braco C", []string{"braco_c", "braco_con"}},
		{"Antebr.", []string{"antebraco", "ant"}},
		{"Coxa", []string{"coxa"}},
		{"Pant.", []string{"pant", "panturrilha"}},
	}
	items := []symmetryItem{}
	for _, candidate := range candidates {
		right := sideMeasure(medidas, "dir", candidate.keys...)
		left := sideMeasure(medidas, "esq", candidate.keys...)
		if right > 0 && left > 0 {
			items = append(items, symmetryItem{label: candidate.label, right: right, left: left})
		}
	}
	return items
}

func reportWhite() reportColor {
	return reportColor{255, 255, 255}
}

func drawCompositionPanel(pdf *fpdf.Fpdf, x, y, w, h float64, av models.Avaliacao, massaGordaKG, massaMagraKG float64) {
	drawPanel(pdf, x, y, w, h, "Composicao corporal")
	fat := clamp(av.MassaGordaPercentual, 0, 100)
	lean := clamp(av.MassaMagraPercentual, 0, 100)
	unclassified := math.Max(0, 100-fat-lean)
	totalForBar := fat + lean + unclassified
	if totalForBar <= 0 {
		totalForBar = 1
	}

	barX := x + 8
	barY := y + 25
	barW := w - 16
	barH := 12.0
	currentX := barX
	segments := []struct {
		label string
		pct   float64
		color reportColor
	}{
		{"Gordura", fat, reportOrange},
		{"Magra", lean, reportGreen},
		{"Nao class.", unclassified, reportLine},
	}
	for _, segment := range segments {
		if segment.pct <= 0 {
			continue
		}
		segW := barW * segment.pct / totalForBar
		setFill(pdf, segment.color)
		pdf.Rect(currentX, barY, segW, barH, "F")
		currentX += segW
	}
	setDraw(pdf, reportLine)
	pdf.Rect(barX, barY, barW, barH, "D")

	pdf.SetXY(x+8, y+43)
	setText(pdf, reportInk)
	pdf.SetFont("Arial", "B", 10)
	pdf.CellFormat(34, 5, fmt.Sprintf("%.1f kg", massaGordaKG), "", 0, "", false, 0, "")
	pdf.CellFormat(34, 5, fmt.Sprintf("%.1f kg", massaMagraKG), "", 1, "", false, 0, "")
	pdf.SetX(x + 8)
	setText(pdf, reportMuted)
	pdf.SetFont("Arial", "", 7)
	pdf.CellFormat(34, 4, "massa gorda", "", 0, "", false, 0, "")
	pdf.CellFormat(34, 4, "massa magra", "", 1, "", false, 0, "")

	drawLegend(pdf, x+8, y+56, []keyValueItem{
		{key: "Gordura", value: fmt.Sprintf("%.1f%%", av.MassaGordaPercentual)},
		{key: "Magra", value: fmt.Sprintf("%.1f%%", av.MassaMagraPercentual)},
	})
}

func drawIMCPanel(pdf *fpdf.Fpdf, x, y, w, h float64, imc float64) {
	drawPanel(pdf, x, y, w, h, "Indice de massa corporal")
	pdf.SetXY(x+8, y+18)
	setText(pdf, reportInk)
	pdf.SetFont("Arial", "B", 20)
	pdf.CellFormat(32, 9, fmt.Sprintf("%.1f", imc), "", 0, "", false, 0, "")
	pdf.SetFont("Arial", "", 8)
	setText(pdf, reportMuted)
	pdf.CellFormat(w-48, 9, pdfText(classificaIMC(imc)), "", 1, "", false, 0, "")

	gaugeX := x + 8
	gaugeY := y + 36
	gaugeW := w - 16
	gaugeH := 7.0
	segments := []struct {
		pct   float64
		color reportColor
	}{
		{14, reportBlue},
		{26, reportGreen},
		{20, reportGold},
		{40, reportRed},
	}
	currentX := gaugeX
	for _, segment := range segments {
		segW := gaugeW * segment.pct / 100
		setFill(pdf, segment.color)
		pdf.Rect(currentX, gaugeY, segW, gaugeH, "F")
		currentX += segW
	}
	setDraw(pdf, reportLine)
	pdf.Rect(gaugeX, gaugeY, gaugeW, gaugeH, "D")

	marker := gaugeX + clamp((imc-15)/(40-15), 0, 1)*gaugeW
	setDraw(pdf, reportInk)
	pdf.SetLineWidth(0.7)
	pdf.Line(marker, gaugeY-2, marker, gaugeY+gaugeH+2)
	pdf.SetLineWidth(0.2)

	pdf.SetXY(gaugeX, y+49)
	setText(pdf, reportMuted)
	pdf.SetFont("Arial", "", 6.8)
	pdf.CellFormat(gaugeW/4, 4, "baixo", "", 0, "L", false, 0, "")
	pdf.CellFormat(gaugeW/4, 4, "adequado", "", 0, "C", false, 0, "")
	pdf.CellFormat(gaugeW/4, 4, "sobrepeso", "", 0, "C", false, 0, "")
	pdf.CellFormat(gaugeW/4, 4, "alto", "", 1, "R", false, 0, "")
}

func drawHistoryPanel(pdf *fpdf.Fpdf, x, y, w, h float64, historico []models.Avaliacao) {
	drawPanel(pdf, x, y, w, h, "Evolucao do aluno")
	if len(historico) < 2 {
		pdf.SetXY(x+8, y+24)
		setText(pdf, reportMuted)
		pdf.SetFont("Arial", "", 8)
		pdf.MultiCell(w-16, 4.5, "Cadastre novas avaliacoes para habilitar graficos comparativos de peso e percentual de gordura.", "", "C", false)
		return
	}

	labels := make([]string, 0, len(historico))
	pesos := make([]float64, 0, len(historico))
	gorduras := make([]float64, 0, len(historico))
	for _, item := range historico {
		labels = append(labels, shortDate(item.DataAvaliacao))
		pesos = append(pesos, item.Peso)
		gorduras = append(gorduras, item.MassaGordaPercentual)
	}

	drawLineChart(pdf, x+9, y+17, (w-25)/2, h-25, "Peso (kg)", labels, pesos, reportPrimary)
	drawLineChart(pdf, x+16+(w-25)/2, y+17, (w-25)/2, h-25, "Gordura (%)", labels, gorduras, reportOrange)
}

func drawLineChart(pdf *fpdf.Fpdf, x, y, w, h float64, title string, labels []string, values []float64, color reportColor) {
	pdf.SetXY(x, y-4)
	setText(pdf, reportMuted)
	pdf.SetFont("Arial", "B", 7)
	pdf.CellFormat(w, 4, pdfText(title), "", 1, "", false, 0, "")

	plotY := y + 3
	plotH := h - 11
	minV, maxV := minMax(values)
	if math.Abs(maxV-minV) < 0.01 {
		minV -= 1
		maxV += 1
	}
	setDraw(pdf, reportLine)
	pdf.Line(x, plotY+plotH, x+w, plotY+plotH)
	pdf.Line(x, plotY, x, plotY+plotH)
	for i := 1; i <= 2; i++ {
		yy := plotY + plotH*float64(i)/3
		pdf.Line(x, yy, x+w, yy)
	}

	setDraw(pdf, color)
	pdf.SetLineWidth(0.6)
	var lastX, lastY float64
	for i, value := range values {
		px := x
		if len(values) > 1 {
			px = x + float64(i)*w/float64(len(values)-1)
		}
		py := plotY + plotH - ((value-minV)/(maxV-minV))*plotH
		if i > 0 {
			pdf.Line(lastX, lastY, px, py)
		}
		setFill(pdf, color)
		pdf.Circle(px, py, 1.2, "F")
		lastX, lastY = px, py
	}
	pdf.SetLineWidth(0.2)

	setText(pdf, reportMuted)
	pdf.SetFont("Arial", "", 6.3)
	pdf.SetXY(x, plotY+plotH+1.8)
	pdf.CellFormat(w/2, 3, pdfText(labels[0]), "", 0, "L", false, 0, "")
	pdf.CellFormat(w/2, 3, pdfText(labels[len(labels)-1]), "", 1, "R", false, 0, "")
	pdf.SetXY(x, plotY-1)
	pdf.CellFormat(w, 3, fmt.Sprintf("%.1f -> %.1f", values[0], values[len(values)-1]), "", 0, "R", false, 0, "")
}

func drawMeasurementsPanel(pdf *fpdf.Fpdf, x, y, w float64, medidas map[string]any) float64 {
	items := measurementItems(medidas)
	rows := math.Ceil(float64(maxInt(1, len(items))) / 2)
	h := 22 + rows*8
	if h < 58 {
		h = 58
	}
	drawPanel(pdf, x, y, w, h, "Medidas corporais")
	if len(items) == 0 {
		pdf.SetXY(x+8, y+25)
		setText(pdf, reportMuted)
		pdf.SetFont("Arial", "", 8)
		pdf.CellFormat(w-16, 5, "Nenhuma medida corporal cadastrada.", "", 0, "C", false, 0, "")
		return y + h
	}

	maxValue := 1.0
	for _, item := range items {
		if item.value > maxValue {
			maxValue = item.value
		}
	}
	half := (len(items) + 1) / 2
	drawMeasurementColumn(pdf, x+8, y+18, (w-24)/2, items[:half], maxValue)
	drawMeasurementColumn(pdf, x+16+(w-24)/2, y+18, (w-24)/2, items[half:], maxValue)
	return y + h
}

func drawMeasurementColumn(pdf *fpdf.Fpdf, x, y, w float64, items []measureItem, maxValue float64) {
	for i, item := range items {
		rowY := y + float64(i)*8
		setText(pdf, reportInk)
		pdf.SetFont("Arial", "", 7.2)
		pdf.SetXY(x, rowY)
		pdf.CellFormat(34, 3.8, pdfText(item.label), "", 0, "", false, 0, "")
		pdf.CellFormat(14, 3.8, fmt.Sprintf("%.1f", item.value), "", 0, "R", false, 0, "")

		barX := x + 51
		barW := w - 51
		setFill(pdf, reportLine)
		pdf.Rect(barX, rowY+1.1, barW, 2.4, "F")
		setFill(pdf, reportPrimary)
		pdf.Rect(barX, rowY+1.1, barW*item.value/maxValue, 2.4, "F")
	}
}

func drawAnamnesePanel(pdf *fpdf.Fpdf, x, y, w, h float64, anamnese map[string]any) {
	items := []keyValueItem{
		{key: "Nascimento", value: formatDateBR(stringValue(anamnese, "nascimento"))},
		{key: "Sexo", value: stringValue(anamnese, "sexo")},
		{key: "Objetivos", value: joinAny(anamnese["objetivos"])},
		{key: "Queixa", value: stringValue(anamnese, "queixa_principal")},
	}
	if historico, ok := anamnese["historico"].(map[string]any); ok {
		items = append(items,
			keyValueItem{key: "Lesoes", value: stringValue(historico, "lesoes")},
			keyValueItem{key: "Doencas", value: stringValue(historico, "doencas")},
			keyValueItem{key: "Medicamentos", value: stringValue(historico, "medicamentos")},
			keyValueItem{key: "Dores", value: stringValue(historico, "dores")},
			keyValueItem{key: "Dor 0-10", value: stringValue(historico, "dor_escala")},
			keyValueItem{key: "Restricoes", value: stringValue(historico, "restricoes")},
		)
	}
	if estilo, ok := anamnese["estilo_vida"].(map[string]any); ok {
		items = append(items,
			keyValueItem{key: "Sono", value: fmt.Sprint(estilo["sono"])},
			keyValueItem{key: "Estresse", value: stringValue(estilo, "estresse")},
			keyValueItem{key: "Fumante", value: stringValue(estilo, "fumante")},
			keyValueItem{key: "Alcool", value: stringValue(estilo, "alcool")},
			keyValueItem{key: "Atividade", value: stringValue(estilo, "atividade_atual")},
		)
	}
	drawKeyValuePanel(pdf, x, y, w, h, "Anamnese", items)
}

func drawPARQPanel(pdf *fpdf.Fpdf, x, y, w, h float64, parq map[string]any) {
	items := []keyValueItem{{key: "Risco", value: parqStatus(parq)}}
	if respostas, ok := parq["respostas"].(map[string]any); ok {
		keys := make([]string, 0, len(respostas))
		for key := range respostas {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			items = append(items, keyValueItem{key: strings.ToUpper(key), value: fmt.Sprint(respostas[key])})
		}
	}
	drawKeyValuePanel(pdf, x, y, w, h, "PAR-Q", items)
}

func drawKeyValuePanel(pdf *fpdf.Fpdf, x, y, w, h float64, title string, items []keyValueItem) {
	drawPanel(pdf, x, y, w, h, title)
	rowY := y + 16
	for _, item := range items {
		value := strings.TrimSpace(item.value)
		if value == "" || value == "<nil>" {
			value = "-"
		}
		setText(pdf, reportMuted)
		pdf.SetFont("Arial", "B", 6.8)
		pdf.SetXY(x+7, rowY)
		pdf.CellFormat(25, 4, pdfText(strings.ToUpper(item.key)), "", 0, "", false, 0, "")
		setText(pdf, reportInk)
		pdf.SetFont("Arial", "", 7.3)
		pdf.CellFormat(w-39, 4, pdfText(value), "", 1, "", false, 0, "")
		rowY += 6
		if rowY > y+h-5 {
			break
		}
	}
}

func drawPanel(pdf *fpdf.Fpdf, x, y, w, h float64, title string) {
	setFill(pdf, reportSurface)
	setDraw(pdf, reportLine)
	pdf.RoundedRect(x, y, w, h, 2.4, "1234", "DF")
	setText(pdf, reportPrimaryDk)
	pdf.SetFont("Arial", "B", 9)
	pdf.SetXY(x+7, y+6)
	pdf.CellFormat(w-14, 4, pdfText(strings.ToUpper(title)), "", 1, "", false, 0, "")
	setDraw(pdf, reportLine)
	pdf.Line(x+7, y+14, x+w-7, y+14)
}

func drawLegend(pdf *fpdf.Fpdf, x, y float64, items []keyValueItem) {
	for i, item := range items {
		dotX := x + float64(i)*33
		color := reportOrange
		if i == 1 {
			color = reportGreen
		}
		setFill(pdf, color)
		pdf.Circle(dotX+1.5, y+1.5, 1.5, "F")
		pdf.SetXY(dotX+5, y)
		setText(pdf, reportMuted)
		pdf.SetFont("Arial", "", 6.7)
		pdf.CellFormat(28, 3.2, pdfText(item.key+" "+item.value), "", 0, "", false, 0, "")
	}
}

func setText(pdf *fpdf.Fpdf, color reportColor) {
	pdf.SetTextColor(color.r, color.g, color.b)
}

func setFill(pdf *fpdf.Fpdf, color reportColor) {
	pdf.SetFillColor(color.r, color.g, color.b)
}

func setDraw(pdf *fpdf.Fpdf, color reportColor) {
	pdf.SetDrawColor(color.r, color.g, color.b)
}

func historicoComAtual(historico []models.Avaliacao, atual models.Avaliacao) []models.Avaliacao {
	out := append([]models.Avaliacao{}, historico...)
	found := false
	for _, item := range out {
		if item.ID == atual.ID {
			found = true
			break
		}
	}
	if !found {
		out = append(out, atual)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].DataAvaliacao == out[j].DataAvaliacao {
			return out[i].ID < out[j].ID
		}
		return out[i].DataAvaliacao < out[j].DataAvaliacao
	})
	return out
}

func classificaIMC(imc float64) string {
	switch {
	case imc <= 0:
		return "sem dados"
	case imc < 18.5:
		return "baixo peso"
	case imc < 25:
		return "faixa adequada"
	case imc < 30:
		return "sobrepeso"
	default:
		return "elevado"
	}
}

func imcColor(imc float64) reportColor {
	switch {
	case imc <= 0:
		return reportMuted
	case imc < 18.5:
		return reportBlue
	case imc < 25:
		return reportGreen
	case imc < 30:
		return reportGold
	default:
		return reportRed
	}
}

func classificaGordura(percentual float64, sexo string) string {
	sexo = normalizeText(sexo)
	if percentual <= 0 {
		return "sem dados"
	}
	if strings.Contains(sexo, "femin") || strings.Contains(sexo, "mulher") {
		switch {
		case percentual < 20:
			return "baixo"
		case percentual <= 30:
			return "moderado"
		default:
			return "alto"
		}
	}
	switch {
	case percentual < 12:
		return "baixo"
	case percentual <= 22:
		return "moderado"
	default:
		return "alto"
	}
}

func gorduraColor(percentual float64) reportColor {
	switch {
	case percentual <= 0:
		return reportMuted
	case percentual <= 22:
		return reportGreen
	case percentual <= 30:
		return reportGold
	default:
		return reportRed
	}
}

func parqStatus(parq map[string]any) string {
	if value, ok := boolAny(parq["risco"]); ok {
		if value {
			return "Revisar"
		}
		return "Liberado"
	}
	raw := strings.TrimSpace(fmt.Sprint(parq["risco"]))
	if raw == "" || raw == "<nil>" || raw == "false" {
		return "Liberado"
	}
	return "Revisar"
}

func parqColor(parq map[string]any) reportColor {
	if parqStatus(parq) == "Revisar" {
		return reportRed
	}
	return reportGreen
}

func boolAny(value any) (bool, bool) {
	switch v := value.(type) {
	case bool:
		return v, true
	case string:
		normalized := normalizeText(v)
		if normalized == "true" || normalized == "sim" {
			return true, true
		}
		if normalized == "false" || normalized == "nao" || normalized == "não" {
			return false, true
		}
	}
	return false, false
}

func measurementItems(medidas map[string]any) []measureItem {
	items := []measureItem{}
	if tronco, ok := medidas["tronco"].(map[string]any); ok {
		items = appendMeasure(items, "Ombro", tronco["ombro"])
		items = appendMeasure(items, "Torax insp.", tronco["torax_inspirado"])
		items = appendMeasure(items, "Torax relax.", tronco["torax_relaxado"])
		items = appendMeasure(items, "Cintura", tronco["cintura"])
		items = appendMeasure(items, "Abdome", tronco["abdome"])
		items = appendMeasure(items, "Quadril", tronco["quadril"])
	}
	if membros, ok := medidas["membros"].(map[string]any); ok {
		if dir, ok := membros["dir"].(map[string]any); ok {
			items = appendMeasure(items, "Braco D rel.", dir["braco_r"])
			items = appendMeasure(items, "Braco D cont.", dir["braco_c"])
			items = appendMeasure(items, "Antebraco D", dir["antebraco"])
			items = appendMeasure(items, "Coxa D", dir["coxa"])
			items = appendMeasure(items, "Panturrilha D", dir["pant"])
		}
		if esq, ok := membros["esq"].(map[string]any); ok {
			items = appendMeasure(items, "Braco E rel.", esq["braco_r"])
			items = appendMeasure(items, "Braco E cont.", esq["braco_c"])
			items = appendMeasure(items, "Antebraco E", esq["antebraco"])
			items = appendMeasure(items, "Coxa E", esq["coxa"])
			items = appendMeasure(items, "Panturrilha E", esq["pant"])
		}
	}
	if len(items) == 0 {
		items = appendMeasure(items, "Ombro", medidas["ombro"])
		items = appendMeasure(items, "Torax insp.", firstValue(medidas, "torax_inspirado", "torax_insp"))
		items = appendMeasure(items, "Torax relax.", firstValue(medidas, "torax_relaxado", "torax_rel"))
		items = appendMeasure(items, "Cintura", medidas["cintura"])
		items = appendMeasure(items, "Abdome", medidas["abdome"])
		items = appendMeasure(items, "Quadril", medidas["quadril"])
		items = appendMeasure(items, "Braco D rel.", firstValue(medidas, "braco_rel_d", "braco_r_d"))
		items = appendMeasure(items, "Braco E rel.", firstValue(medidas, "braco_rel_e", "braco_r_e"))
		items = appendMeasure(items, "Braco D cont.", firstValue(medidas, "braco_con_d", "braco_c_d"))
		items = appendMeasure(items, "Braco E cont.", firstValue(medidas, "braco_con_e", "braco_c_e"))
		items = appendMeasure(items, "Antebraco D", firstValue(medidas, "ant_d", "antebraco_d"))
		items = appendMeasure(items, "Antebraco E", firstValue(medidas, "ant_e", "antebraco_e"))
		items = appendMeasure(items, "Coxa D", medidas["coxa_d"])
		items = appendMeasure(items, "Coxa E", medidas["coxa_e"])
		items = appendMeasure(items, "Panturrilha D", medidas["pant_d"])
		items = appendMeasure(items, "Panturrilha E", medidas["pant_e"])
	}
	if dobras, ok := medidas["dobras"].(map[string]any); ok {
		items = appendMeasure(items, "Dobra triceps", dobras["triceps"])
		items = appendMeasure(items, "Dobra subesc.", dobras["subescapular"])
		items = appendMeasure(items, "Dobra supra.", dobras["suprailiaca"])
		items = appendMeasure(items, "Dobra abd.", dobras["abdominal"])
		items = appendMeasure(items, "Dobra coxa", dobras["coxa"])
		items = appendMeasure(items, "Dobra peit.", dobras["peitoral"])
		items = appendMeasure(items, "Dobra axilar", dobras["axilar_media"])
		items = appendMeasure(items, "Dobra pant.", dobras["panturrilha"])
	}
	return items
}

func firstValue(m map[string]any, keys ...string) any {
	for _, key := range keys {
		if value, ok := m[key]; ok {
			return value
		}
	}
	return nil
}

func appendMeasure(items []measureItem, label string, value any) []measureItem {
	number, ok := measureNumber(value)
	if !ok || number <= 0 {
		return items
	}
	return append(items, measureItem{label: label, value: number})
}

func measureNumber(value any) (float64, bool) {
	switch v := value.(type) {
	case float64:
		return v, true
	case float32:
		return float64(v), true
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	case json.Number:
		number, err := v.Float64()
		return number, err == nil
	case string:
		clean := strings.TrimSpace(strings.ReplaceAll(v, ",", "."))
		clean = strings.TrimSuffix(clean, "cm")
		number, err := strconv.ParseFloat(strings.TrimSpace(clean), 64)
		return number, err == nil
	default:
		return 0, false
	}
}

func formatDateBR(value string) string {
	value = strings.TrimSpace(value)
	if len(value) >= 10 && value[4] == '-' && value[7] == '-' {
		return fmt.Sprintf("%s/%s/%s", value[8:10], value[5:7], value[:4])
	}
	if value == "" {
		return "-"
	}
	return value
}

func shortDate(value string) string {
	br := formatDateBR(value)
	if len(br) >= 5 {
		return br[:5]
	}
	return br
}

func minMax(values []float64) (float64, float64) {
	if len(values) == 0 {
		return 0, 1
	}
	minV := values[0]
	maxV := values[0]
	for _, value := range values[1:] {
		if value < minV {
			minV = value
		}
		if value > maxV {
			maxV = value
		}
	}
	padding := math.Max((maxV-minV)*0.12, 0.2)
	return minV - padding, maxV + padding
}

func clamp(value, minValue, maxValue float64) float64 {
	if value < minValue {
		return minValue
	}
	if value > maxValue {
		return maxValue
	}
	return value
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func normalizeText(value string) string {
	replacer := strings.NewReplacer(
		"á", "a", "à", "a", "ã", "a", "â", "a",
		"é", "e", "ê", "e",
		"í", "i",
		"ó", "o", "õ", "o", "ô", "o",
		"ú", "u",
		"ç", "c",
		"Á", "a", "À", "a", "Ã", "a", "Â", "a",
		"É", "e", "Ê", "e",
		"Í", "i",
		"Ó", "o", "Õ", "o", "Ô", "o",
		"Ú", "u",
		"Ç", "c",
	)
	return strings.ToLower(replacer.Replace(strings.TrimSpace(value)))
}

func sectionTitle(pdf *fpdf.Fpdf, title string) {
	pdf.Ln(2)
	pdf.SetFont("Arial", "B", 12)
	pdf.SetTextColor(0, 51, 102)
	pdf.CellFormat(0, 7, pdfText(title), "", 1, "", false, 0, "")
	pdf.SetTextColor(0, 0, 0)
}

func metricGrid(pdf *fpdf.Fpdf, values []string) {
	pdf.SetFont("Arial", "", 9)
	for i, value := range values {
		pdf.CellFormat(63, 6, pdfText(value), "1", 0, "", false, 0, "")
		if (i+1)%3 == 0 {
			pdf.Ln(-1)
		}
	}
	if len(values)%3 != 0 {
		pdf.Ln(-1)
	}
	pdf.Ln(2)
}

func writeKeyValue(pdf *fpdf.Fpdf, key string, value string) {
	value = strings.TrimSpace(value)
	if value == "" || value == "<nil>" {
		value = "-"
	}
	pdf.SetFont("Arial", "B", 8)
	pdf.CellFormat(42, 5, pdfText(key)+":", "", 0, "", false, 0, "")
	pdf.SetFont("Arial", "", 8)
	pdf.MultiCell(0, 5, pdfText(value), "", "", false)
}

func rawMap(raw json.RawMessage) map[string]any {
	out := map[string]any{}
	if len(raw) == 0 {
		return out
	}
	_ = json.Unmarshal(raw, &out)
	return out
}

func stringValue(m map[string]any, key string) string {
	if value, ok := m[key]; ok && value != nil {
		return fmt.Sprint(value)
	}
	return ""
}

func joinAny(value any) string {
	switch v := value.(type) {
	case []any:
		parts := make([]string, 0, len(v))
		for _, item := range v {
			parts = append(parts, fmt.Sprint(item))
		}
		return strings.Join(parts, ", ")
	case []string:
		return strings.Join(v, ", ")
	case string:
		return v
	default:
		if value == nil {
			return ""
		}
		return fmt.Sprint(value)
	}
}

func formatMeasure(value any) string {
	if value == nil {
		return ""
	}
	switch v := value.(type) {
	case float64:
		return fmt.Sprintf("%.1f cm", v)
	case float32:
		return fmt.Sprintf("%.1f cm", v)
	case int:
		return fmt.Sprintf("%d cm", v)
	default:
		return fmt.Sprint(v)
	}
}

func sugestaoAvaliacao(av models.Avaliacao, anamnese map[string]any, medidas map[string]any) string {
	parts := []string{}
	if profissional, ok := medidas["profissional"].(map[string]any); ok {
		if observacoes := strings.TrimSpace(stringValue(profissional, "observacoes")); observacoes != "" {
			parts = append(parts, observacoes)
		}
		if recomendacoes := strings.TrimSpace(stringValue(profissional, "recomendacoes")); recomendacoes != "" {
			parts = append(parts, "Recomendacoes: "+recomendacoes)
		}
	}
	objetivos := strings.ToLower(joinAny(anamnese["objetivos"]))
	if strings.Contains(objetivos, "hipertrofia") {
		parts = append(parts, "Priorizar progressao de carga, volume controlado e acompanhamento de recuperacao.")
	}
	if strings.Contains(objetivos, "emagrecimento") {
		parts = append(parts, "Priorizar densidade de treino, gasto calorico e controle de pausas.")
	}
	if av.Peso > 0 && av.Altura > 0 {
		imc := av.Peso / math.Pow(av.Altura, 2)
		if imc >= 30 {
			parts = append(parts, "IMC elevado: incluir trabalho cardiorrespiratorio progressivo e monitorar sinais de fadiga.")
		}
	}
	if av.MassaGordaPercentual > 0 && av.MassaGordaPercentual > 31 {
		parts = append(parts, "Percentual de gordura elevado: combinar treino resistido com estrategias metabolicas.")
	}
	if len(parts) == 0 {
		parts = append(parts, "Manter acompanhamento periodico e ajustar o treino conforme evolucao das medidas e objetivo.")
	}
	return strings.Join(parts, " ")
}

func pdfText(value string) string {
	value = strings.ReplaceAll(value, "\r\n", "\n")
	value = strings.ReplaceAll(value, "\r", "\n")
	replacements := strings.NewReplacer(
		"–", "-",
		"—", "-",
		"•", "-",
		"“", "\"",
		"”", "\"",
		"’", "'",
	)
	value = replacements.Replace(value)
	value = asciiFold(value)
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return r
		}
		if r < 32 {
			return -1
		}
		return r
	}, value)
}

func asciiFold(value string) string {
	replacements := strings.NewReplacer(
		"Ã¡", "a",
		"Ã ", "a",
		"Ã£", "a",
		"Ã¢", "a",
		"Ã©", "e",
		"Ãª", "e",
		"Ã­", "i",
		"Ã³", "o",
		"Ãµ", "o",
		"Ã´", "o",
		"Ãº", "u",
		"Ã§", "c",
		"Ã", "A",
		"Ã€", "A",
		"Ãƒ", "A",
		"Ã‚", "A",
		"Ã‰", "E",
		"ÃŠ", "E",
		"Ã", "I",
		"Ã“", "O",
		"Ã•", "O",
		"Ã”", "O",
		"Ãš", "U",
		"Ã‡", "C",
		"á", "a",
		"à", "a",
		"ã", "a",
		"â", "a",
		"é", "e",
		"ê", "e",
		"í", "i",
		"ó", "o",
		"õ", "o",
		"ô", "o",
		"ú", "u",
		"ç", "c",
		"Á", "A",
		"À", "A",
		"Ã", "A",
		"Â", "A",
		"É", "E",
		"Ê", "E",
		"Í", "I",
		"Ó", "O",
		"Õ", "O",
		"Ô", "O",
		"Ú", "U",
		"Ç", "C",
	)
	return replacements.Replace(value)
}

func maxFloat(a float64, b float64) float64 {
	if a > b {
		return a
	}
	return b
}
