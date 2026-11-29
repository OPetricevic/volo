# Intent Parser

## Overview

The intent parser converts raw voice transcripts into structured commands. It uses a **hybrid approach**: a fine-tuned DistilBERT model (ONNX) decides the intent, a fast rule-based parser handles exact browser-control commands ("go back", "close tab", "scroll down") and supplies the site/query when it agrees with the model. Without a model, the rules decide alone.

```
"open youtube play lofi hip hop"
            │
            ▼
┌───────────────────────────────────┐
│       Rule-Based Parser            │  ~1ms
│                                    │
│  Regex patterns + keyword matching │
│  + fuzzy site resolution           │
│                                    │
│  confidence = 0.92 ✓               │──→ Execute immediately
└───────────────────────────────────┘
            │
     confidence < 0.80
            │
            ▼
┌───────────────────────────────────┐
│       DistilBERT (ONNX)           │  ~8ms
│                                    │
│  Fine-tuned intent classifier      │
│  + slot extraction                 │
│                                    │
│  confidence = 0.88 ✓               │──→ Execute
└───────────────────────────────────┘
```

---

## Intent Categories

| Intent | Description | Example |
|--------|-------------|---------|
| `search` | Google search for a query | "search react hooks tutorial" |
| `navigate` | Open a known site | "open youtube", "go to github" |
| `open-and-search` | Open site + search within it | "open youtube lofi beats" |
| `open-and-play` | Open site + search + autoplay | "open youtube play lofi" |
| `browser-control` | Tab/navigation control | "go back", "close tab", "scroll down" |

---

## Slot Types

| Slot | Description | Example values |
|------|-------------|---------------|
| `target` | The site/app to interact with | youtube, github, spotify, gmail |
| `query` | Search terms or content to find | "lofi beats", "react hooks", "jazz" |

---

## Rule-Based Parser

### Location

- **Extension:** `src/shared/parser.ts` (TypeScript, runs client-side)
- **API:** `internal/intent/parser.go` (Go, runs server-side)

Both implementations are functionally identical — same rules, same priority order.

### Priority Order

The parser tries patterns in this order. First match wins.

```
1. Browser control (exact match)
   "go back" → { action: "browser-control", query: "back" }
   "close tab" → { action: "browser-control", query: "close-tab" }
   "scroll down" → { action: "browser-control", query: "scroll-down" }

2. Open + play (regex: open [site] play [query])
   "open youtube play lofi" → { action: "open-and-play", target: "youtube", query: "lofi" }

3. Open + search (regex: open [site] [query])
   "open youtube lofi beats" → { action: "open-and-search", target: "youtube", query: "lofi beats" }

4. Navigate (regex: open|go to|goto [site])
   "open youtube" → { action: "navigate", target: "youtube" }
   "open example.com" → { action: "navigate", target: "https://example.com" }

5. Search (regex: search for|search|look up|find [query])
   "search for react hooks" → { action: "search", query: "react hooks" }

6. Fallback (entire text becomes a Google search)
   "where does burek come from" → { action: "search", query: "where does burek come from", confidence: 0.6 }
```

### Site Resolution

When the parser encounters a site name, it resolves it through three layers:

```
Input: "tube"
  │
  ├─ 1. Direct match in SITE_MAP?     "tube" → ✗
  ├─ 2. Alias match?                   "tube" → "youtube" ✓
  └─ 3. Partial/contains match?        (fallback)

Aliases:
  tube → youtube
  yt   → youtube
  gh   → github
  tw   → twitter
  so   → stackoverflow
```

### URL Building

After parsing, the result includes an `execute_url` for the client to navigate to:

| Action | URL Pattern |
|--------|-------------|
| search | `https://www.google.com/search?q={query}` |
| navigate | `SITE_MAP[target]` (e.g., `https://www.youtube.com`) |
| open-and-search | `SEARCH_MAP[target](query)` (e.g., YouTube search URL) |
| open-and-play | Same as open-and-search (client handles autoplay) |
| browser-control | No URL — executed via Chrome APIs |

### Confidence Scores

| Match type | Confidence |
|-----------|-----------|
| Browser control (exact) | 0.95 |
| Open + play (regex + known site) | 0.92 |
| Navigate (known site) | 0.92 |
| Open + search (regex + known site) | 0.90 |
| Search (explicit keyword) | 0.90 |
| Navigate (raw URL with dot) | 0.85 |
| Fallback (unknown pattern) | 0.60 |

The threshold for falling back to the ML model is **0.80**. Anything below that gets sent to DistilBERT.

---

## DistilBERT Model (Phase 3)

### When It's Used

The model is only called when:
1. Rule-based confidence < 0.80 (ambiguous command)
2. No regex pattern matched (novel phrasing)

Examples that would trigger the model:
- "find that video about golang I watched yesterday"
- "play some chill music"
- "take me to my email"
- "what's the weather"

### Architecture

```
┌─────────────────────────────────────────────────┐
│  DistilBERT (67M params)                         │
│                                                  │
│  Input: tokenized transcript                     │
│                                                  │
│  ┌────────────────────────────────────────────┐  │
│  │  [CLS] play some chill music [SEP]         │  │
│  └────────────────────────────────────────────┘  │
│                    │                             │
│         ┌─────────┴─────────┐                    │
│         ▼                   ▼                    │
│  ┌─────────────┐    ┌─────────────┐             │
│  │ Intent Head │    │  Slot Head  │             │
│  │ (classify)  │    │ (per-token) │             │
│  └─────────────┘    └─────────────┘             │
│         │                   │                    │
│         ▼                   ▼                    │
│  "open-and-play"    target: null                 │
│  confidence: 0.88   query: "chill music"         │
└─────────────────────────────────────────────────┘
```

### Two-Head Design

1. **Intent classification head** — Softmax over 5 intent labels. Uses the `[CLS]` token embedding.
2. **Slot extraction head** — Per-token BIO tagging (B-target, I-target, B-query, I-query, O). Identifies which words are the target and which are the query.

### Training Data Requirements

~500-1000 labeled examples covering:
- Simple commands (same as rule-based handles)
- Ambiguous commands (the model's real value)
- Variations and paraphrases
- Edge cases (partial site names, slang, typos from speech recognition)

See [volo-model/docs/DATASET.md](../../volo-model/docs/DATASET.md) for format details.

### ONNX Integration in Go

```go
// Loaded once at startup
type ModelParser struct {
    session   *ort.AdvancedSession
    tokenizer *WordPieceTokenizer
    labels    []string  // ["search", "navigate", "open-and-search", ...]
}

// Called only when rule-based confidence < 0.80
func (m *ModelParser) Parse(transcript string) Result {
    // 1. Tokenize (WordPiece, same as HuggingFace)
    tokens := m.tokenizer.Encode(transcript, 64) // max 64 tokens

    // 2. Run ONNX inference
    intentLogits, slotLogits := m.session.Run(tokens)

    // 3. Decode intent (argmax of softmax)
    intent := m.labels[argmax(intentLogits)]
    confidence := softmax(intentLogits)[argmax(intentLogits)]

    // 4. Decode slots (BIO tags → spans)
    target, query := decodeSlots(slotLogits, tokens)

    return Result{
        Action:     intent,
        Target:     target,
        Query:      query,
        Confidence: confidence,
    }
}
```

### Performance

| Metric | Value |
|--------|-------|
| Model size (quantized) | ~65 MB |
| Inference time (CPU) | ~8ms |
| Memory usage | ~150 MB |
| Max input length | 64 tokens (~50 words) |

This is fast enough to run on every request without noticeable latency. The rule-based parser still handles 80%+ of commands at ~1ms.

---

## Hybrid Flow (Complete)

The code is `internal/intent/hybrid.go`. In short:

```go
func (h *HybridParser) Parse(transcript string) Result {
    result := h.rules.Parse(transcript)

    // No model loaded: rules only.
    if h.model == nil { return result }

    // Precise browser-control commands are final (rules score them 0.9+).
    if result.Action == "browser-control" && result.Confidence >= ruleTrustConfidence { return result }

    ml := h.model.Parse(transcript)
    if ml == nil { return result }

    // The model sometimes calls "search wikipedia for X" a plain search; naming a known site as the
    // place to search is explicit, so that verdict is overridden to open-and-search.
    action := ml.Action
    if action == "search" && looksLikeSiteSearch(transcript) { action = "open-and-search" }

    // Model and confident rules (>= 0.80) agree: keep the rules' site/query/URL.
    if action == result.Action && result.Confidence >= ruleAgreeConfidence { return result }

    // Otherwise the model's intent wins and extractEntities fills in site, query and URL.
    res := extractEntities(action, transcript)
    res.Action, res.Confidence = action, ml.Confidence
    return res
}
```

**Why model-first.** On 100 unseen hand-written phrasings the rules alone were right 27% of the time and the model 71%. The earlier policy (rules first; the model only if more confident than the rules) scored 52%: the model is under-confident, so its correct answers lost to the rules' default 0.6, and the loose rules ("open X") claimed 0.9 while being wrong more often than right. The model-first policy scored 71% on the deployed API with model 0.1.0; after the 2026-11-29 retrain (model 0.2.0) the deployed system scores 96% on that set and 88% on a second, cleaner one (see `volo-model/README.md`). Re-measure after any change with `python volo-model/scripts/eval_api.py https://<api>`.

### Entity extraction (`internal/intent/extract.go`)

The model returns only an intent, so a model-decided result used to have no site, query or URL. `extractEntities` now fills them in with rules:

- A registry of about 90 well-known sites (name, home URL, search URL template), matched longest name first (`google maps` beats `google`).
- `navigate`: Target is the site, URL its home page. `open-and-search`: Target, Query and the site's search URL (a Google search of "site query" when the site has no known search URL). `open-and-play`: the site if one from the registry is named, otherwise YouTube; Query is the media with the play verbs stripped. `search`: Query with request words stripped ("tell me about X" becomes "X"), Google URL.
- `browser-control`: Query holds a canonical control name (`back`, `forward`, `reload`, `new-tab`, `close-tab`, `next-tab`, `previous-tab`, `scroll-up`, `scroll-down`, `scroll-top`, `scroll-bottom`, `zoom-in`, `zoom-out`, `zoom-reset`, `bookmark`, `print`, `fullscreen`, `exit-fullscreen`, `incognito`, `reopen-tab`, `stop`, `duplicate-tab`, `mute-tab`, `home`, `find-in-page`); no URL.
- Unknown sites: the name is guessed from the sentence shape ("find X on rei" gives Target `rei`) and the URL is a Google search for "name query", never an invented domain. Weak spot: unknown multi-word sites and unusual phrasings.

Tests: `extract_test.go` is a development table (tuned against, all pass) and `extract_fresh_test.go` holds phrasings written after the code was frozen (59 of 60 on the first run; the miss was fixed and moved to the development table). Both were written by the code's author, so real accuracy is lower. Sending 11 unseen phrasings to staging gave 9 fully right; the 2 wrong ones were the model misreading verbs it never saw ("swing by", "hop on"), not extraction.

---

## Continuous Improvement

The system gets better over time without retraining:

### Short-term (frequency model)
- Track which commands a user runs most often
- Boost those in suggestions
- Time-of-day weighting (morning = email, evening = youtube)

### Medium-term (correction logging)
- If user says something, gets a result, then immediately says it differently → log as correction
- These corrections become training data for the next model version

### Long-term (model retraining)
- Batch new training examples from corrections + new patterns
- Retrain model (10 min on CPU)
- Export new ONNX file
- Hot-swap on the server (`docker compose restart volo-api`)

---

## Testing the Parser

### Unit Tests (both implementations)

```bash
# Go (28 tests)
go test ./internal/intent/ -v

# TypeScript (41 tests including parser)
cd volo-extension && npm test
```

### What's Tested

- All 5 intent categories with multiple phrasings
- Fuzzy site matching (aliases, partial matches)
- Case insensitivity
- Raw URL detection
- Confidence score ranges
- URL building for each action type
- Edge cases (empty input, very long input, special characters)

### Manual Testing

For the ML model (once trained):
```bash
# Test inference directly
cd volo-model
python scripts/evaluate.py --input "play some jazz on spotify"
# → { intent: "open-and-play", target: "spotify", query: "jazz", confidence: 0.91 }
```
