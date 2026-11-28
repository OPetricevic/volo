//go:build !onnx

package intent

// onnx_stub.go — used when the binary is built without the `onnx` build tag
// (the default: `go build ./...`, tests, Windows dev). The ML fallback is
// simply disabled and the rule-based parser handles everything.
//
// Build with `-tags onnx` (CGO_ENABLED=1 + the onnxruntime shared library)
// to get the real implementation in onnx_runtime.go.

// initOnnxSession is a no-op without the `onnx` build tag.
func initOnnxSession(_ *ModelParser, _ string) bool {
	return false
}

// runOnnxInference is a no-op without the `onnx` build tag.
func runOnnxInference(_ *ModelParser, _ []int64, _ []int64) []float32 {
	return nil
}
