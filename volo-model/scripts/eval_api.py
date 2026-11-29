"""Score the intent model as deployed, through a running Volo API.

Why through the API: that is the whole system users get (ONNX model + the Go parser around it), it needs
no Python ML dependencies, and it works against staging.

    python scripts/eval_api.py https://api.<staging domain> [data/heldout_eval.json]

Needs only the standard library. It registers a throwaway anonymous device, sends each utterance to
POST /api/v1/command, compares the returned action with the label, then clears that device's history.
data/heldout_eval.json is hand-written phrasing that deliberately avoids the training templates, so the
number it reports is a far better guide than the 100% the templated eval set gives.
"""
import json
import sys
import time
import urllib.error
import urllib.request
from collections import Counter, defaultdict


def call(base, method, path, token=None, body=None):
    req = urllib.request.Request(
        base + path,
        method=method,
        data=json.dumps(body).encode() if body is not None else None,
        headers={"Content-Type": "application/json", **({"Authorization": f"Bearer {token}"} if token else {})},
    )
    try:
        with urllib.request.urlopen(req, timeout=15) as r:
            return r.status, json.loads(r.read() or b"{}")
    except urllib.error.HTTPError as e:
        return e.code, {}


def main():
    base = sys.argv[1].rstrip("/")
    path = sys.argv[2] if len(sys.argv) > 2 else "data/heldout_eval.json"
    items = json.load(open(path, encoding="utf-8"))

    status, reg = call(base, "POST", "/api/v1/auth/device", body={"device_id": f"model-eval-{int(time.time())}", "device_name": "model-eval", "platform": "eval"})
    token = reg.get("data", {}).get("token")
    if not token:
        sys.exit(f"device registration failed (HTTP {status})")

    wrong, per = [], defaultdict(lambda: [0, 0])
    confusion = Counter()
    for it in items:
        time.sleep(1.05)  # the API allows ~1 request/second per device (burst ~60)
        for attempt in range(6):  # a 429 means we were too fast, not that the model was wrong: back off and retry
            status, res = call(base, "POST", "/api/v1/command", token, {"transcript": it["text"], "context": {}})
            if status != 429:
                break
            time.sleep(2 + attempt * 2)
        got = res.get("data", {}).get("action", f"HTTP {status}")
        per[it["intent"]][1] += 1
        if got == it["intent"]:
            per[it["intent"]][0] += 1
        else:
            wrong.append((it["text"], it["intent"], got, res.get("data", {}).get("confidence")))
            confusion[(it["intent"], got)] += 1

    call(base, "DELETE", "/api/v1/history", token)  # leave nothing behind

    total = len(items)
    ok = total - len(wrong)
    print(f"\nHeld-out accuracy: {ok}/{total} = {100 * ok / total:.1f}%\n")
    for k, (c, n) in sorted(per.items()):
        print(f"  {k:16s} {c:3d}/{n:<3d} {100 * c / n:5.1f}%")
    if confusion:
        print("\nMost common confusions (expected -> got):")
        for (exp, got), n in confusion.most_common(8):
            print(f"  {n:2d}x  {exp} -> {got}")
    if wrong:
        print("\nMisses:")
        for text, exp, got, conf in wrong:
            print(f"  [{exp} -> {got}] ({conf}) {text}")


if __name__ == "__main__":
    main()
