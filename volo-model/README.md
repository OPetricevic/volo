# Volo Model

ML training pipeline for the Volo intent classifier. Fine-tunes DistilBERT for voice command classification, exports to ONNX for the Go backend.

## Quick Start (no Docker — Windows/macOS/Linux)

```bash
python -m venv .venv && source .venv/bin/activate      # Windows: .venv/Scripts/activate
pip install torch --index-url https://download.pytorch.org/whl/cpu
pip install transformers datasets accelerate onnx onnxruntime pandas numpy scikit-learn pyyaml tqdm

cd volo-model
python scripts/prepare_dataset.py   # SNIPS download is optional; falls back to custom examples
python scripts/train.py             # ~2 min on CPU for the default dataset
python scripts/export_onnx.py       # fp32 + int8 ONNX, verifies parity with PyTorch

# install into the API (the .onnx is gitignored)
cp models/volo-intent-quantized.onnx ../volo-api/models/intent.onnx
```

`export_onnx.py` fails loudly if the ONNX output does not match PyTorch, and drops the int8 model if
it disagrees with fp32 on the eval set. Verify the Go side with the real model:

```bash
cd ../volo-api
export VOLO_ONNXRUNTIME_LIB=/path/to/libonnxruntime.so   # or onnxruntime.dll
CGO_ENABLED=1 go test -tags onnx -run ONNX -v ./internal/intent
```

> **Read this before trusting the model.** The default dataset is small and templated, so its 100% on
> `data/eval.json` means nothing. `data/heldout_eval.json` holds 100 hand-written phrasings that avoid
> the original training templates, and `data/heldout2_eval.json` holds 75 more that use sites and sentence
> frames deliberately kept out of the extra training data (`scripts/generate_extra.py`), so it is the
> honest generalisation test. Scoring the original shipped model on the first set (2026-11-29):
>
> | Setup | Held-out accuracy |
> |---|---|
> | Rule parser only | 27% |
> | ONNX model only | **71%** (search 20/20, browser-control 18/20, navigate 12/20, open-and-play 14/20, open-and-search 7/20) |
> | Previous hybrid policy (rules first, model overrides only if *more confident* than the rules) | 52% |
> | **Deployed hybrid now** (model decides; rules only win for exact browser-control commands) | **71%** (same split as the model alone; measured through staging with `eval_api.py`) |
>
> The model is under-confident (a correct "close tab" scores 0.50), so the old policy rarely let it beat
> the rules' default 0.6 and discarded its correct answers; and when the rules claimed >= 0.8 confidence
> they were wrong 10 times out of 18. The policy was changed (2026-11-29) so the model's intent wins
> unless a precise browser-control rule matched, which recovered the 19 points. What is left is the model
> itself: it mislabels open-and-search, navigate and open-and-play phrasings as plain search. Fixing that
> needs more and more varied training data, and a way to get the site/query when the model decides the
> intent (it returns only an intent, so model-decided results carry no site or query).
>
> **Retrained 2026-11-29 (model 0.2.0)** with about 2,300 extra, more varied phrasings added to the
> original set (`python scripts/generate_extra.py`, then `train.py`, which loads `extra_train.json` and
> `extra_eval.json` when present; both held-out sets are never loaded). Model alone, int8 ONNX:
>
> | Test set | model 0.1.0 | model 0.2.0 |
> |---|---|---|
> | `heldout_eval.json` (100; shares some everyday frames and sites with the new training data, so it flatters 0.2.0) | 71% | 95% |
> | `heldout2_eval.json` (75; unseen sites and frames) | 37% | 88% |
>
> Deployed on staging (model 0.2.0 plus the model-first hybrid policy), measured through the API with
> `eval_api.py`: **96/100 on `heldout_eval.json`** (browser-control 20/20, navigate 20/20, open-and-play
> 20/20, open-and-search 17/20, search 19/20) and **66/75 = 88% on `heldout2_eval.json`** (browser-control
> 14/15, navigate 11/15, open-and-play 14/15, open-and-search 12/15, search 15/15). The 88% is the number
> to trust.
>
> After entity extraction and a narrow override for explicit "search <site> for X" phrasings (both in the
> Go API, not the model) the deployed numbers are **98/100** on `heldout_eval.json` and **67/75 = 89%** on
> `heldout2_eval.json`. The override was written after seeing the first set's misses, so that gain is
> partly tuned; the 89% is still the number to trust.
>
> Remaining misses are mostly sites the model has never seen (arxiv, nasa, wikihow, wolfram alpha...) read
> as plain search, and verbs it never saw in training ("swing by", "hop on"). Model-decided results now
> carry a site, query and URL (see `volo-api/docs/INTENT_PARSER.md`). Next: more verb and site variety in
> the training data, and real opt-in transcripts. Re-measure after each model deploy.
>
> Re-measure after any change: `python scripts/eval_api.py https://<api>` scores the whole deployed system
> (needs only the standard library); keep `data/heldout_eval.json` out of training so it stays honest.

## Quick Start (Docker — recommended)

From the project root:

```bash
docker compose -f docker-compose.dev.yml up -d model
```

Then open Jupyter Lab at **http://localhost:8888** (token: `volo`).

Or run scripts directly:

```bash
docker compose -f docker-compose.dev.yml exec model python scripts/prepare_dataset.py
docker compose -f docker-compose.dev.yml exec model python scripts/train.py
docker compose -f docker-compose.dev.yml exec model python scripts/export_onnx.py
```

## Workflow

```
1. Prepare dataset     →  data/train.json, data/eval.json
2. Train model         →  models/volo-intent/ (HuggingFace checkpoint)
3. Export to ONNX      →  models/volo-intent-quantized.onnx (~65MB)
4. Copy to API         →  ../volo-api/models/
```

### Step 1: Prepare Dataset

```bash
python scripts/prepare_dataset.py
```

Combines SNIPS dataset (remapped to Volo intents) with custom browser command examples. Outputs balanced train/eval splits.

### Step 2: Train

```bash
python scripts/train.py
```

Fine-tunes `distilbert-base-uncased` for ~8 epochs. Takes ~10 minutes on CPU, ~2 minutes on GPU. Outputs accuracy and F1 scores.

### Step 3: Export to ONNX

```bash
python scripts/export_onnx.py
```

Exports to ONNX format + quantizes for smaller size. Verifies the model works.

### Step 4: Deploy

```bash
cp models/volo-intent-quantized.onnx ../volo-api/models/intent.onnx
cp -r models/tokenizer ../volo-api/models/tokenizer
cp models/model-config.json ../volo-api/models/
```

## Project Structure

```
volo-model/
├── data/
│   ├── train.json          Generated training data
│   └── eval.json           Generated evaluation data
├── models/
│   ├── volo-intent/        HuggingFace checkpoint (after training)
│   ├── volo-intent.onnx    Full ONNX export
│   ├── volo-intent-quantized.onnx  Quantized (deploy this)
│   ├── tokenizer/          Tokenizer files for Go
│   └── model-config.json   Labels + config
├── scripts/
│   ├── prepare_dataset.py  Dataset preparation
│   ├── train.py            Model training
│   ├── export_onnx.py      ONNX export + quantization
│   └── evaluate.py         Evaluation + single-input testing
├── notebooks/              Jupyter notebooks for exploration
├── Dockerfile              Python environment
├── requirements.txt        Dependencies
└── README.md               This file
```

## Model Details

| Property | Value |
|----------|-------|
| Base model | distilbert-base-uncased (67M params) |
| Task | Sequence classification (5 intents) |
| Max input length | 64 tokens |
| Training time | ~10 min (CPU) / ~2 min (GPU) |
| ONNX size (quantized) | ~65 MB |
| Inference time | ~8ms (CPU) |

## Intent Labels

| Label | Description | Example |
|-------|-------------|---------|
| search | Web search | "search react hooks" |
| navigate | Open a site | "open youtube" |
| open-and-search | Open site + search | "open youtube lofi" |
| open-and-play | Open site + play | "open youtube play lofi" |
| browser-control | Tab/nav control | "close tab", "go back" |

## Evaluate a Single Input

```bash
python scripts/evaluate.py --input "play some jazz on spotify"
```

Output:
```json
{
  "text": "play some jazz on spotify",
  "intent": "open-and-play",
  "confidence": 0.91,
  "all_scores": { ... }
}
```
