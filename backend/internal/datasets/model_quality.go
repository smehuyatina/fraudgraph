package datasets

import (
	"errors"
	"fmt"
	"strings"
)

const researchMinClassRate = 0.20
const researchMinClassCount = 20
const researchMinROC = 0.60
const researchMaxROCRegression = 0.02
const researchMinPRLift = 0.05

var ErrModelQuality = errors.New("model is blocked from inference")

type ModelQuality struct {
	Allowed             bool             `json:"inference_allowed"`
	Reasons             []string         `json:"reasons"`
	CalibrationFeasible bool             `json:"calibration_feasible"`
	Baseline            *ModelComparison `json:"baseline,omitempty"`
	Specificity         float64          `json:"specificity"`
	HoldoutPositive     int              `json:"holdout_positive"`
	HoldoutNegative     int              `json:"holdout_negative"`
}
type ModelComparison struct {
	Version     string  `json:"version"`
	ROCAUC      float64 `json:"roc_auc"`
	PRAUC       float64 `json:"pr_auc"`
	F1          float64 `json:"f1"`
	Recall      float64 `json:"recall"`
	Specificity float64 `json:"specificity"`
}

func (e Evaluation) specificity() float64 {
	return ratio(e.Confusion.TN, e.Confusion.TN+e.Confusion.FP)
}

func (m ModelArtifact) withQuality() ModelArtifact {
	if m.DatasetType != "elliptic2" {
		return m
	}
	q := &ModelQuality{Reasons: []string{}}
	if m.Version != researchVersion || m.Quality == nil || m.Quality.Baseline == nil {
		q.Reasons = append(q.Reasons, "Train a new Elliptic2 model to obtain a matched holdout comparison.")
		m.Quality = q
		return m
	}
	q.CalibrationFeasible, q.Baseline = m.Quality.CalibrationFeasible, m.Quality.Baseline
	metrics := m.Metrics
	q.HoldoutPositive = metrics.Confusion.TP + metrics.Confusion.FN
	q.HoldoutNegative = metrics.Confusion.TN + metrics.Confusion.FP
	q.Specificity = metrics.specificity()
	if !q.CalibrationFeasible {
		q.Reasons = append(q.Reasons, "Calibration could not find a threshold with at least 20% recall and 20% specificity.")
	}
	if q.HoldoutPositive < researchMinClassCount || q.HoldoutNegative < researchMinClassCount {
		q.Reasons = append(q.Reasons, "The holdout requires at least 20 labeled examples of each class.")
	}
	if metrics.ROCAUC < researchMinROC {
		q.Reasons = append(q.Reasons, "Holdout ROC-AUC is below 0.60.")
	}
	if metrics.ROCAUC < q.Baseline.ROCAUC-researchMaxROCRegression {
		q.Reasons = append(q.Reasons, "Holdout ROC-AUC trails the matched baseline by more than 0.02.")
	}
	if metrics.PRAUC < ratio(q.HoldoutPositive, q.HoldoutPositive+q.HoldoutNegative)+researchMinPRLift {
		q.Reasons = append(q.Reasons, "Holdout PR-AUC is less than 0.05 above the positive-class fraction.")
	}
	if metrics.Recall < researchMinClassRate || q.Specificity < researchMinClassRate {
		q.Reasons = append(q.Reasons, "Holdout recall and specificity must each reach 20%.")
	}
	q.Allowed = len(q.Reasons) == 0
	m.Quality = q
	return m
}

func (m ModelArtifact) requireResearchQuality() error {
	view := m.withQuality()
	if view.Quality == nil || !view.Quality.Allowed {
		if view.Quality != nil {
			return fmt.Errorf("%w: %s", ErrModelQuality, strings.Join(view.Quality.Reasons, " "))
		}
		return ErrModelQuality
	}
	return nil
}
