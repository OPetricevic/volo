package intent

import (
	"testing"
)

func TestHybridParser_RuleBasedOnly(t *testing.T) {
	// With no model directory, hybrid parser uses rule-based only
	h := NewHybridParser("")

	if h.IsModelLoaded() {
		t.Error("expected model not loaded with empty dir")
	}

	// Should still parse correctly using rules
	result := h.Parse("open youtube")
	if result.Action != "navigate" {
		t.Errorf("action = %q, want navigate", result.Action)
	}
	if result.Target == nil || *result.Target != "youtube" {
		t.Error("expected target youtube")
	}
}

func TestHybridParser_HighConfidence_NoFallback(t *testing.T) {
	h := NewHybridParser("") // no model

	// High confidence commands should not need the model
	result := h.Parse("go back")
	if result.Action != "browser-control" {
		t.Errorf("action = %q, want browser-control", result.Action)
	}
	if result.Confidence < 0.80 {
		t.Errorf("confidence = %f, expected >= 0.80", result.Confidence)
	}
}

func TestHybridParser_LowConfidence_WouldFallback(t *testing.T) {
	h := NewHybridParser("") // no model, so fallback returns rule-based result anyway

	// Ambiguous command — rule-based gives low confidence
	result := h.Parse("play some chill music")
	if result.Action == "" {
		t.Error("expected non-empty action")
	}
	// Without model, we get the rule-based fallback (search with low confidence)
	if result.Confidence >= 0.80 {
		t.Errorf("expected low confidence for ambiguous input, got %f", result.Confidence)
	}
}

func TestHybridParser_NonexistentModelDir(t *testing.T) {
	// Should not panic with a nonexistent directory
	h := NewHybridParser("/nonexistent/path/to/models")

	if h.IsModelLoaded() {
		t.Error("expected model not loaded with nonexistent dir")
	}

	// Should still work with rule-based
	result := h.Parse("search react hooks")
	if result.Action != "search" {
		t.Errorf("action = %q, want search", result.Action)
	}
}

// stubModel is a fixed-answer classifier so the combining policy can be tested without ONNX.
type stubModel struct {
	result *Result
	calls  int
}

func (s *stubModel) Parse(string) *Result { s.calls++; return s.result }
func (s *stubModel) IsLoaded() bool       { return true }

func hybridWith(m *stubModel) *HybridParser {
	return &HybridParser{rules: NewParser(), model: m}
}

func TestHybridParser_ModelDecidesWhenRulesAreOnlyGuessing(t *testing.T) {
	// The rules fall back to "search" at 0.6; a low-confidence model answer must still win.
	m := &stubModel{result: &Result{Action: "navigate", Confidence: 0.36}}
	got := hybridWith(m).Parse("open my calendar")
	if got.Action != "navigate" {
		t.Errorf("action = %q, want the model's navigate", got.Action)
	}
}

func TestHybridParser_ModelBeatsLooseRulesEvenWhenRulesAreConfident(t *testing.T) {
	// "open twitter and find posts" matches a loose rule at 0.9 but the model knows better.
	m := &stubModel{result: &Result{Action: "open-and-search", Confidence: 0.55}}
	got := hybridWith(m).Parse("go to reddit and search for mechanical keyboards")
	if got.Action != "open-and-search" {
		t.Errorf("action = %q, want the model's open-and-search over the loose rule", got.Action)
	}
}

func TestHybridParser_BrowserControlRulesAreFinal(t *testing.T) {
	m := &stubModel{result: &Result{Action: "navigate", Confidence: 0.99}}
	for _, phrase := range []string{"go back", "close tab", "scroll down"} {
		got := hybridWith(m).Parse(phrase)
		if got.Action != "browser-control" {
			t.Errorf("%q: action = %q, want browser-control from the rules", phrase, got.Action)
		}
	}
	if m.calls != 0 {
		t.Errorf("model consulted %d times for precise browser-control commands, want 0", m.calls)
	}
}

func TestHybridParser_AgreementKeepsRuleEntities(t *testing.T) {
	m := &stubModel{result: &Result{Action: "navigate", Confidence: 0.97}}
	got := hybridWith(m).Parse("open youtube")
	if got.Action != "navigate" || got.Target == nil || *got.Target != "youtube" || got.ExecuteURL == "" {
		t.Errorf("agreement dropped the rules' entities: %+v", got)
	}
	if got.Confidence != 0.97 {
		t.Errorf("confidence = %v, want the stronger 0.97", got.Confidence)
	}
}

func TestHybridParser_ModelFailureFallsBackToRules(t *testing.T) {
	m := &stubModel{result: nil}
	got := hybridWith(m).Parse("open youtube")
	if got.Action != "navigate" {
		t.Errorf("action = %q, want the rules' navigate when the model returns nothing", got.Action)
	}
}

func TestHybridParser_RuleTrustConfidence(t *testing.T) {
	// Browser-control rules score 0.9-0.95; the trust line must stay at or below that.
	if ruleTrustConfidence > 0.90 {
		t.Errorf("ruleTrustConfidence = %v; scroll rules (0.9) would no longer be trusted", ruleTrustConfidence)
	}
}
