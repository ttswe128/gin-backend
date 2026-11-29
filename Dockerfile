# syntax=docker/dockerfile:1

FROM golang:1.27 AS builder
WORKDIR /workspace

COPY go.mod go.sum ./
RUN go mod download

COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/gin-backend ./cmd/api

FROM gcr.io/distroless/static-debian12:nonroot AS runtime
WORKDIR /app

COPY --from=builder /out/gin-backend /app/gin-backend

ENV SERVER_PORT=8080 \
    GIN_MODE=release \
    GOMEMLIMIT=384MiB

EXPOSE 8080

HEALTHCHECK --interval=15s --timeout=3s --start-period=20s --retries=3 \
    CMD ["/app/gin-backend", "healthcheck"]

ENTRYPOINT ["/app/gin-backend"]
