//go:build onnx

package intent

import (
	"log/slog"
	"os"
	"runtime"
	"sync"

	ort "github.com/yalue/onnxruntime_go"
)

// onnx_runtime.go — real ONNX Runtime inference (github.com/yalue/onnxruntime_go).
//
// Requires CGO_ENABLED=1 and the onnxruntime shared library at runtime:
//   Linux:   libonnxruntime.so   (or set VOLO_ONNXRUNTIME_LIB)
//   Windows: onnxruntime.dll     (or set VOLO_ONNXRUNTIME_LIB)

var (
	ortInitOnce sync.Once
	ortInitErr  error
)

// onnxState is stored in ModelParser.session.
type onnxState struct {
	mu        sync.Mutex
	session   *ort.DynamicAdvancedSession
	numLabels int64
}

func ortLibraryPath() string {
	if p := os.Getenv("VOLO_ONNXRUNTIME_LIB"); p != "" {
		return p
	}
	if runtime.GOOS == "windows" {
		return "onnxruntime.dll"
	}
	return "libonnxruntime.so"
}

func initOnnxSession(mp *ModelParser, onnxPath string) bool {
	ortInitOnce.Do(func() {
		ort.SetSharedLibraryPath(ortLibraryPath())
		ortInitErr = ort.InitializeEnvironment()
	})
	if ortInitErr != nil {
		slog.Warn("onnxruntime init failed", "lib", ortLibraryPath(), "error", ortInitErr)
		return false
	}

	session, err := ort.NewDynamicAdvancedSession(
		onnxPath,
		[]string{"input_ids", "attention_mask"},
		[]string{"logits"},
		nil,
	)
	if err != nil {
		slog.Warn("failed to create ONNX session", "path", onnxPath, "error", err)
		return false
	}

	mp.session = &onnxState{session: session, numLabels: int64(len(mp.labels))}
	return true
}

func runOnnxInference(mp *ModelParser, inputIDs, attentionMask []int64) []float32 {
	st, ok := mp.session.(*onnxState)
	if !ok || st == nil {
		return nil
	}

	shape := ort.NewShape(1, int64(len(inputIDs)))
	ids, err := ort.NewTensor(shape, inputIDs)
	if err != nil {
		slog.Warn("onnx: input_ids tensor", "error", err)
		return nil
	}
	defer ids.Destroy()

	mask, err := ort.NewTensor(shape, attentionMask)
	if err != nil {
		slog.Warn("onnx: attention_mask tensor", "error", err)
		return nil
	}
	defer mask.Destroy()

	out, err := ort.NewEmptyTensor[float32](ort.NewShape(1, st.numLabels))
	if err != nil {
		slog.Warn("onnx: output tensor", "error", err)
		return nil
	}
	defer out.Destroy()

	st.mu.Lock()
	err = st.session.Run([]ort.Value{ids, mask}, []ort.Value{out})
	st.mu.Unlock()
	if err != nil {
		slog.Warn("onnx: inference failed", "error", err)
		return nil
	}

	// Copy: the tensor's backing memory is freed by the deferred Destroy.
	logits := make([]float32, len(out.GetData()))
	copy(logits, out.GetData())
	return logits
}
