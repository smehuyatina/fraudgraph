package datasets

import (
	"cmp"
	"context"
	"errors"
	"math"
	"slices"
	"strconv"
)

const ellipticVersion = "elliptic1-degree-logreg-v1"
const researchBaselineVersion = "elliptic2-structure-logreg-v1"
const researchVersion = "elliptic2-structure-logreg-v2"

type featureVector [12]float64

type ModelArtifact struct {
	EdgeSource        string        `json:"edge_source,omitempty"`
	ID                string        `json:"id"`
	Version           string        `json:"version"`
	DatasetType       string        `json:"dataset_type"`
	TrainingSHA       string        `json:"training_sha256"`
	Features          []string      `json:"features"`
	Mean              []float64     `json:"mean"`
	Scale             []float64     `json:"scale"`
	Coefficients      []float64     `json:"coefficients"`
	Intercept         float64       `json:"intercept"`
	Threshold         float64       `json:"threshold"`
	TrainingLabels    int           `json:"training_labels"`
	CalibrationLabels int           `json:"calibration_labels"`
	Metrics           Evaluation    `json:"holdout"`
	Quality           *ModelQuality `json:"quality,omitempty"`
	Limits            []string      `json:"limitations"`
}
type Evaluation struct {
	Precision float64           `json:"precision"`
	Recall    float64           `json:"recall"`
	F1        float64           `json:"f1"`
	ROCAUC    float64           `json:"roc_auc"`
	PRAUC     float64           `json:"pr_auc"`
	Confusion Confusion         `json:"confusion"`
	Curve     []PrecisionRecall `json:"precision_recall"`
}
type Confusion struct {
	TP int `json:"tp"`
	FP int `json:"fp"`
	TN int `json:"tn"`
	FN int `json:"fn"`
}
type PrecisionRecall struct {
	Precision float64 `json:"precision"`
	Recall    float64 `json:"recall"`
}
type Inference struct {
	Components   int          `json:"components,omitempty"`
	ModelID      string       `json:"model_id"`
	Version      string       `json:"version"`
	Threshold    float64      `json:"threshold"`
	Transactions int          `json:"transactions"`
	Indicators   int          `json:"indicators"`
	Predictions  []Prediction `json:"sample_predictions"`
}
type Prediction struct {
	ComponentID   string  `json:"component_id,omitempty"`
	TransactionID string  `json:"transaction_id,omitempty"`
	Score         float64 `json:"model_score"`
	Indicator     bool    `json:"indicator"`
}
type observation struct {
	step  int
	label string
	x     featureVector
}
type pair struct {
	score    float64
	positive bool
}

func modelFeatures(id uint64, g *ellipticNetwork) featureVector {
	node := g.nodes[id]
	degree := [2]int{}
	for i, edges := range [][]uint64{node.in, node.out} {
		for _, neighbor := range edges {
			if g.nodes[neighbor].step == node.step {
				degree[i]++
			}
		}
	}
	return featureVector{math.Log1p(float64(degree[0])), math.Log1p(float64(degree[1]))}
}
func (m *ModelArtifact) standardize(x featureVector) featureVector {
	for i := range m.Scale {
		x[i] = (x[i] - m.Mean[i]) / m.Scale[i]
	}
	return x
}
func logistic(x float64) float64 {
	return 1 / (1 + math.Exp(-min(40, max(-40, x))))
}
func (m *ModelArtifact) probability(x featureVector) float64 {
	return m.score(m.standardize(x))
}

func (m *ModelArtifact) score(x featureVector) float64 {
	logit := m.Intercept
	for i, weight := range m.Coefficients {
		logit += x[i] * weight
	}
	return logistic(logit)
}

func trainElliptic(ctx context.Context, job Scan, g *ellipticNetwork) (*ModelArtifact, error) {
	ids := make([]uint64, 0, len(g.nodes))
	for id := range g.nodes {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	m := &ModelArtifact{ID: job.ID, Version: ellipticVersion, DatasetType: "elliptic1", TrainingSHA: job.DatasetSHA256,
		Features: []string{"log1p within-timestep incoming degree", "log1p within-timestep outgoing degree"},
		Limits: []string{"Structural research baseline. Score is uncalibrated and is not a fraud probability.",
			"Timesteps 1–29 train the model, 30–39 choose the threshold and 40–49 evaluate the held-out labels.",
			"Unknown labels are excluded from fitting and evaluation. Scores do not change the operational risk points."}}
	var normalization, training, calibration, holdout []observation
	for _, id := range ids {
		node := g.nodes[id]
		row := observation{node.step, node.label, modelFeatures(id, g)}
		if row.step <= 29 {
			normalization = append(normalization, row)
		}
		if row.label == "unknown" {
			continue
		}
		switch {
		case row.step <= 29:
			training = append(training, row)
		case row.step <= 39:
			calibration = append(calibration, row)
		default:
			holdout = append(holdout, row)
		}
	}
	return fitModel(ctx, m, normalization, training, calibration, holdout, 1)
}

func positiveLabel(value string) bool {
	return value == "illicit" || value == "suspicious"
}

func modelClasses(rows []observation) (int, int) {
	p, n := 0, 0
	for _, row := range rows {
		if positiveLabel(row.label) {
			p++
		} else {
			n++
		}
	}
	return p, n
}

func fitModel(ctx context.Context, m *ModelArtifact, normalization, training, calibration, holdout []observation, minClass int) (*ModelArtifact, error) {
	for _, set := range [][]observation{training, calibration, holdout} {
		p, n := modelClasses(set)
		if p < minClass || n < minClass {
			return nil, errors.New("Each training, calibration and holdout partition needs more observations of both source classes.")
		}
	}
	width := len(m.Features)
	m.Mean, m.Scale, m.Coefficients = make([]float64, width), make([]float64, width), make([]float64, width)
	for _, row := range normalization {
		for i := range m.Mean {
			m.Mean[i] += row.x[i]
		}
	}
	for i := range m.Mean {
		m.Mean[i] /= float64(len(normalization))
	}
	for _, row := range normalization {
		for i := range m.Scale {
			delta := row.x[i] - m.Mean[i]
			m.Scale[i] += delta * delta
		}
	}
	for i := range m.Scale {
		m.Scale[i] = math.Sqrt(m.Scale[i] / float64(len(normalization)))
		if m.Scale[i] < 1e-9 {
			m.Scale[i] = 1
		}
	}
	positive, negative := modelClasses(training)
	m.TrainingLabels, m.CalibrationLabels = len(training), len(calibration)
	for i := range training {
		training[i].x = m.standardize(training[i].x)
	}
	for range 100 {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		var bias float64
		var gradient featureVector
		for _, row := range training {
			f := row.x
			p := m.score(f)
			delta := p / (2 * float64(negative))
			if positiveLabel(row.label) {
				delta = (p - 1) / (2 * float64(positive))
			}
			bias += delta
			for i := range m.Coefficients {
				gradient[i] += delta * f[i]
			}
		}
		m.Intercept -= 0.2 * bias
		for i := range m.Coefficients {
			m.Coefficients[i] -= 0.2 * (gradient[i] + 0.01*m.Coefficients[i])
		}
	}
	score := func(rows []observation) []pair {
		out := make([]pair, 0, len(rows))
		for _, row := range rows {
			out = append(out, pair{m.probability(row.x), positiveLabel(row.label)})
		}
		return out
	}
	minRate := 0.0
	if m.Version == researchVersion {
		minRate = researchMinClassRate
	}
	var calibrated bool
	m.Threshold, calibrated = calibrate(score(calibration), minRate)
	if m.Version == researchVersion {
		m.Quality = &ModelQuality{CalibrationFeasible: calibrated}
	}
	m.Metrics = evaluate(score(holdout), m.Threshold)
	return m, nil
}

func calibrate(rows []pair, minClassRate float64) (float64, bool) {
	slices.SortFunc(rows, func(a, b pair) int { return cmp.Compare(b.score, a.score) })
	positive := 0
	for _, row := range rows {
		if row.positive {
			positive++
		}
	}
	best, threshold := -1.0, 0.5
	tp, fp := 0, 0
	for i, row := range rows {
		if row.positive {
			tp++
		} else {
			fp++
		}
		if i+1 < len(rows) && row.score == rows[i+1].score {
			continue
		}
		negative := len(rows) - positive
		if ratio(tp, positive) < minClassRate || ratio(negative-fp, negative) < minClassRate {
			continue
		}
		f1 := ratio(2*tp, positive+tp+fp)
		if f1 > best {
			best, threshold = f1, row.score
		}
	}
	return threshold, best >= 0
}
func evaluate(rows []pair, threshold float64) Evaluation {
	var out Evaluation
	pos, neg := 0, 0
	for _, row := range rows {
		if row.positive {
			pos++
			if row.score >= threshold {
				out.Confusion.TP++
			} else {
				out.Confusion.FN++
			}
		} else {
			neg++
			if row.score >= threshold {
				out.Confusion.FP++
			} else {
				out.Confusion.TN++
			}
		}
	}
	c := out.Confusion
	out.Precision, out.Recall = ratio(c.TP, c.TP+c.FP), ratio(c.TP, c.TP+c.FN)
	out.F1 = ratio(2*c.TP, 2*c.TP+c.FP+c.FN)
	slices.SortFunc(rows, func(a, b pair) int { return cmp.Compare(b.score, a.score) })
	tp, fp, totalPoints := 0, 0, 0
	lastR, lastP, lastF := 0.0, 1.0, 0.0
	out.Curve = []PrecisionRecall{{Precision: 1, Recall: 0}}
	for i, row := range rows {
		if row.positive {
			tp++
		} else {
			fp++
		}
		if i+1 < len(rows) && row.score == rows[i+1].score {
			continue
		}
		r, p, f := ratio(tp, pos), ratio(tp, tp+fp), ratio(fp, neg)
		out.PRAUC += (r - lastR) * (p + lastP) / 2
		out.ROCAUC += (f - lastF) * (r + lastR) / 2
		lastR, lastP, lastF = r, p, f
		if totalPoints%max(1, (len(rows)+126)/127) == 0 || i+1 == len(rows) {
			out.Curve = append(out.Curve, PrecisionRecall{Precision: p, Recall: r})
		}
		totalPoints++
	}
	return out
}
func ratio(a, b int) float64 {
	if b == 0 {
		return 0
	}
	return float64(a) / float64(b)
}
func scoreElliptic(ctx context.Context, model *ModelArtifact, graph *EllipticSummary, g *ellipticNetwork) (*Inference, error) {
	out := &Inference{ModelID: model.ID, Version: model.Version, Threshold: model.Threshold, Transactions: len(g.nodes), Predictions: []Prediction{}}
	for id := range g.nodes {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if model.probability(modelFeatures(id, g)) >= model.Threshold {
			out.Indicators++
		}
	}
	for _, node := range graph.Neighborhood {
		id, _ := strconv.ParseUint(node.ID, 10, 64)
		p := model.probability(modelFeatures(id, g))
		out.Predictions = append(out.Predictions, Prediction{TransactionID: node.ID, Score: p, Indicator: p >= model.Threshold})
	}
	return out, nil
}

func (e *Scanner) Models() []ModelArtifact {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]ModelArtifact, 0)
	for _, job := range e.jobs {
		if job.Status == "completed" && job.Model != nil {
			out = append(out, job.Model.withQuality())
		}
	}
	slices.SortFunc(out, func(a, b ModelArtifact) int { return cmp.Compare(a.ID, b.ID) })
	return out
}
