package intent

import "log/slog"

// ruleTrustConfidence is the confidence at which a rule-based browser-control match is final.
// Only browser-control rules ("go back", "close tab", "scroll down", ...) are precise enough to be
// trusted over the model; they score 0.9 or higher. The looser rules ("open X", "search X", ...) score
// 0.6-0.92 but were measured to be wrong more often than not on unseen phrasing, so they never
// override the model.
const ruleTrustConfidence = 0.90

// intentModel is the classifier the hybrid parser consults. *ModelParser implements it.
type intentModel interface {
	Parse(transcript string) *Result
	IsLoaded() bool
}

// HybridParser combines the rule-based parser with the ML intent model.
type HybridParser struct {
	rules *Parser
	model intentModel
}

// NewHybridParser creates a hybrid parser.
// If modelDir is empty or model fails to load, only rule-based parsing is used.
func NewHybridParser(modelDir string) *HybridParser {
	rules := NewParser()

	var model intentModel
	if modelDir != "" {
		mp := NewModelParser(modelDir)
		if mp.IsLoaded() {
			slog.Info("hybrid parser: rule-based + ML model active")
			model = mp
		} else {
			slog.Info("hybrid parser: ML model not available, rule-based only")
		}
	} else {
		slog.Info("hybrid parser: no model directory configured, rule-based only")
	}

	return &HybridParser{rules: rules, model: model}
}

// Parse decides the intent. The model is the primary classifier: on held-out phrasing it was right 71%
// of the time against 27% for the rules, and the old "rules first unless the model is more confident"
// policy scored 52% because the model's correct answers are often under-confident. So:
//
//  1. Exact/near-exact browser-control commands go to the rules (precise, instant).
//  2. Otherwise, if the model is available, its intent wins.
//  3. When model and rules agree on the intent, the rules' extracted site/query/URL are kept.
//     When they disagree the model's intent is returned without entities (the model predicts only
//     the intent; extracting the site and query for it is separate work).
//  4. With no model, the rules' result is returned as before.
func (h *HybridParser) Parse(transcript string) Result {
	result := h.rules.Parse(transcript)

	if h.model == nil {
		return result
	}
	if result.Action == "browser-control" && result.Confidence >= ruleTrustConfidence {
		return result
	}

	ml := h.model.Parse(transcript)
	if ml == nil {
		return result
	}

	if ml.Action == result.Action {
		if ml.Confidence > result.Confidence {
			result.Confidence = ml.Confidence
		}
		return result
	}

	slog.Debug("ML model decides intent",
		"transcript", transcript,
		"rule_action", result.Action,
		"rule_conf", result.Confidence,
		"ml_action", ml.Action,
		"ml_conf", ml.Confidence,
	)
	return *ml
}

// IsModelLoaded returns whether the ML model is active.
func (h *HybridParser) IsModelLoaded() bool {
	return h.model != nil && h.model.IsLoaded()
}
