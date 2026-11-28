"""
Export the trained DistilBERT model to ONNX format.

Uses plain torch.onnx.export + onnxruntime dynamic quantization (no `optimum`
dependency, which lags behind new `transformers` releases).

Usage:
    python scripts/export_onnx.py

Outputs (in models/):
    volo-intent.onnx            — fp32 ONNX model
    volo-intent-quantized.onnx  — int8 dynamic-quantized (smaller, faster); only
                                  kept if it agrees with fp32 on the eval set
    tokenizer/                  — HuggingFace tokenizer (vocab.txt is what Go uses)
    model-config.json           — labels + max length for the Go backend

Model I/O (what volo-api/internal/intent/onnx_runtime.go expects):
    inputs : input_ids [batch, 64] int64, attention_mask [batch, 64] int64
    output : logits    [batch, 5]  float32
"""

import json
from pathlib import Path

import numpy as np
import onnxruntime as ort
import torch
from onnxruntime.quantization import QuantType, quantize_dynamic
from transformers import AutoModelForSequenceClassification, AutoTokenizer

WORKSPACE = Path("/workspace")
MODEL_DIR = WORKSPACE / "models/volo-intent" if WORKSPACE.exists() else Path("models/volo-intent")
OUTPUT_DIR = WORKSPACE / "models" if WORKSPACE.exists() else Path("models")
DATA_DIR = WORKSPACE / "data" if WORKSPACE.exists() else Path("data")

LABELS = ["search", "navigate", "open-and-search", "open-and-play", "browser-control"]
MAX_LENGTH = 64

FP32_PATH = OUTPUT_DIR / "volo-intent.onnx"
INT8_PATH = OUTPUT_DIR / "volo-intent-quantized.onnx"


def load_pytorch():
    tokenizer = AutoTokenizer.from_pretrained(str(MODEL_DIR))
    # "eager" attention: the SDPA mask logic in transformers 5 does not trace faithfully
    # to ONNX (padded inputs gave different logits than PyTorch). Same math, exportable graph.
    model = AutoModelForSequenceClassification.from_pretrained(str(MODEL_DIR), attn_implementation="eager")
    model.eval()
    return model, tokenizer


def encode(tokenizer, texts):
    return tokenizer(
        texts, return_tensors="np", max_length=MAX_LENGTH, padding="max_length", truncation=True
    )


def export_onnx(model, tokenizer):
    print("=== ONNX Export ===\n")
    OUTPUT_DIR.mkdir(parents=True, exist_ok=True)

    sample = tokenizer(
        ["open youtube play lofi"], return_tensors="pt",
        max_length=MAX_LENGTH, padding="max_length", truncation=True,
    )

    class Wrapper(torch.nn.Module):
        """Return a plain logits tensor (not a ModelOutput) so export is clean."""

        def __init__(self, inner):
            super().__init__()
            self.inner = inner

        def forward(self, input_ids, attention_mask):
            return self.inner(input_ids=input_ids, attention_mask=attention_mask).logits

    # The wrapper must be in eval mode: torch.onnx.export restores the module's original
    # mode afterwards, which would otherwise flip the inner model back to train mode
    # (dropout on) and make later PyTorch-vs-ONNX comparisons noisy.
    wrapper = Wrapper(model).eval()
    with torch.no_grad():
        torch.onnx.export(
            wrapper,
            (sample["input_ids"], sample["attention_mask"]),
            str(FP32_PATH),
            input_names=["input_ids", "attention_mask"],
            output_names=["logits"],
            dynamic_axes={
                "input_ids": {0: "batch"},
                "attention_mask": {0: "batch"},
                "logits": {0: "batch"},
            },
            opset_version=17,
            dynamo=False,  # legacy TorchScript exporter: stable, no onnxscript needed
        )
    print(f"Exported: {FP32_PATH} ({FP32_PATH.stat().st_size / 1024 / 1024:.1f} MB)")


def quantize():
    print("\n=== Quantization (int8 dynamic) ===\n")
    quantize_dynamic(str(FP32_PATH), str(INT8_PATH), weight_type=QuantType.QInt8)
    print(f"Quantized: {INT8_PATH} ({INT8_PATH.stat().st_size / 1024 / 1024:.1f} MB)")


def export_tokenizer_config(tokenizer):
    print("\n=== Tokenizer Config ===\n")
    tokenizer.save_pretrained(str(OUTPUT_DIR / "tokenizer"))

    config = {
        "model_name": "distilbert-base-uncased",
        "max_length": MAX_LENGTH,
        "labels": LABELS,
        "label2id": {label: i for i, label in enumerate(LABELS)},
        "id2label": {str(i): label for i, label in enumerate(LABELS)},
        "vocab_size": tokenizer.vocab_size,
    }
    config_path = OUTPUT_DIR / "model-config.json"
    with open(config_path, "w") as f:
        json.dump(config, f, indent=2)
    print(f"Config: {config_path}")


def run_onnx(path, enc):
    session = ort.InferenceSession(str(path), providers=["CPUExecutionProvider"])
    out = session.run(None, {
        "input_ids": enc["input_ids"].astype(np.int64),
        "attention_mask": enc["attention_mask"].astype(np.int64),
    })
    return out[0]


def eval_texts():
    """Eval transcripts (for the parity check); falls back to a few built-ins."""
    path = DATA_DIR / "eval.json"
    if path.exists():
        with open(path) as f:
            return [item["text"] if "text" in item else item["transcript"] for item in json.load(f)]
    return [
        "open youtube play lofi", "search react hooks", "go to github",
        "open spotify play jazz", "close tab", "scroll down",
    ]


def verify(model, tokenizer):
    """ONNX must match PyTorch; drop the int8 model if it disagrees with fp32."""
    print("\n=== Verification ===\n")
    model.eval()
    texts = eval_texts()
    enc = encode(tokenizer, texts)

    with torch.no_grad():
        torch_logits = model(
            input_ids=torch.from_numpy(enc["input_ids"]),
            attention_mask=torch.from_numpy(enc["attention_mask"]),
        ).logits.numpy()

    fp32_logits = run_onnx(FP32_PATH, enc)
    max_diff = float(np.abs(torch_logits - fp32_logits).max())
    print(f"fp32 ONNX vs PyTorch: max |logit diff| = {max_diff:.6f}")
    assert max_diff < 1e-3, "fp32 ONNX output does not match PyTorch"

    torch_pred = torch_logits.argmax(axis=1)
    int8_pred = run_onnx(INT8_PATH, enc).argmax(axis=1)
    agree = float((int8_pred == torch_pred).mean())
    print(f"int8 vs fp32 prediction agreement on {len(texts)} examples: {agree:.1%}")
    if agree < 0.97:
        print("int8 disagrees too often — removing it; use volo-intent.onnx instead")
        INT8_PATH.unlink()
        return FP32_PATH
    return INT8_PATH


def smoke_test(path, tokenizer):
    print("\n=== Smoke test ===\n")
    for text in ["open youtube play lofi", "search react hooks", "go to github", "close tab"]:
        logits = run_onnx(path, encode(tokenizer, [text]))[0]
        probs = np.exp(logits - logits.max())
        probs /= probs.sum()
        i = int(probs.argmax())
        print(f"  {text!r:32} -> {LABELS[i]:16} ({probs[i]:.3f})")


def main():
    model, tokenizer = load_pytorch()
    export_onnx(model, tokenizer)
    quantize()
    export_tokenizer_config(tokenizer)
    best = verify(model, tokenizer)
    smoke_test(best, tokenizer)

    print("\n=== Done ===")
    print("\nFiles ready for the Go backend:")
    print(f"  {best}   (copy to volo-api/models/intent.onnx)")
    print(f"  {OUTPUT_DIR / 'tokenizer/'}   (volo-api/models/tokenizer/)")
    print(f"  {OUTPUT_DIR / 'model-config.json'}   (volo-api/models/model-config.json)")


if __name__ == "__main__":
    main()
