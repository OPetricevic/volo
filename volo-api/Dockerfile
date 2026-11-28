# ── onnxruntime shared library (version must match yalue/onnxruntime_go) ──
FROM python:3.12-slim-bookworm AS ort
ARG ORT_VERSION=1.31.0
RUN pip install --no-cache-dir onnxruntime==${ORT_VERSION} \
 && cp /usr/local/lib/python3.12/site-packages/onnxruntime/capi/libonnxruntime.so.${ORT_VERSION} /libonnxruntime.so

# ── Build (glibc + cgo: onnxruntime does not work on Alpine/musl) ──
FROM golang:1.26-bookworm AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=1 GOOS=linux go build -tags onnx -o volo-api ./cmd/server

# ── Runtime ──
FROM debian:bookworm-slim
RUN apt-get update \
 && apt-get install -y --no-install-recommends ca-certificates curl \
 && rm -rf /var/lib/apt/lists/*
WORKDIR /app
COPY --from=ort /libonnxruntime.so /usr/local/lib/libonnxruntime.so
COPY --from=builder /app/volo-api .
COPY --from=builder /app/migrations ./migrations
COPY --from=builder /app/models ./models
ENV VOLO_ONNXRUNTIME_LIB=/usr/local/lib/libonnxruntime.so \
    VOLO_MODEL_PATH=/app/models
EXPOSE 8080
CMD ["./volo-api"]
