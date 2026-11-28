//go:build onnx

package intent

import (
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// Reference values come from running the same quantized model + the HuggingFace
// tokenizer in Python (onnxruntime). They verify that the Go tokenizer and the
// Go ONNX binding reproduce the training-time pipeline.
//
// Needs: models/intent.onnx (see volo-model/README.md) and the onnxruntime shared
// library via VOLO_ONNXRUNTIME_LIB. Skipped when either is missing.
func loadTestModel(t *testing.T) *ModelParser {
	t.Helper()
	dir := filepath.Join("..", "..", "models")
	if _, err := os.Stat(filepath.Join(dir, "intent.onnx")); err != nil {
		t.Skip("models/intent.onnx not present (gitignored; train + export first)")
	}
	if os.Getenv("VOLO_ONNXRUNTIME_LIB") == "" {
		t.Skip("VOLO_ONNXRUNTIME_LIB not set")
	}
	mp := NewModelParser(dir)
	if !mp.IsLoaded() {
		t.Fatal("model failed to load (see logs)")
	}
	return mp
}

func TestONNXTokenizerMatchesHuggingFace(t *testing.T) {
	mp := loadTestModel(t)
	cases := map[string][]int64{
		"go to github": {101, 2175, 2000, 21025, 2705, 12083, 102},
		"close tab":    {101, 2485, 21628, 102},
		"Hey, search for the best pizza in Vienna!": {101, 4931, 1010, 3945, 2005, 1996, 2190, 10733, 1999, 6004, 999, 102},
	}
	for text, want := range cases {
		ids, _ := mp.tokenize(text)
		if !reflect.DeepEqual(ids[:len(want)], want) {
			t.Errorf("%q: got %v want %v", text, ids[:len(want)], want)
		}
		for _, v := range ids[len(want):] {
			if v != 0 {
				t.Errorf("%q: expected zero padding after SEP, got %v", text, ids)
				break
			}
		}
	}
}

func TestONNXPredictionsMatchPython(t *testing.T) {
	mp := loadTestModel(t)
	cases := []struct {
		text  string
		label string
		conf  float64
	}{
		{"open youtube play lofi", "open-and-play", 0.8425},
		{"search react hooks", "search", 0.8615},
		{"go to github", "navigate", 0.7219},
		{"close tab", "browser-control", 0.5034},
		{"Hey, search for the best pizza in Vienna!", "search", 0.8493},
		{"open spotify and play some jazz", "open-and-play", 0.7819},
	}
	for _, c := range cases {
		res := mp.Parse(c.text)
		if res == nil {
			t.Fatalf("%q: nil result", c.text)
		}
		if res.Action != c.label {
			t.Errorf("%q: action %q, want %q", c.text, res.Action, c.label)
		}
		if math.Abs(res.Confidence-c.conf) > 0.005 {
			t.Errorf("%q: confidence %.4f, want %.4f ±0.005", c.text, res.Confidence, c.conf)
		}
	}
}

func TestONNXConcurrentInference(t *testing.T) {
	mp := loadTestModel(t)
	done := make(chan *Result, 32)
	for i := 0; i < 32; i++ {
		go func() { done <- mp.Parse("open youtube play lofi") }()
	}
	for i := 0; i < 32; i++ {
		if r := <-done; r == nil || r.Action != "open-and-play" {
			t.Fatalf("concurrent result wrong: %+v", r)
		}
	}
}
