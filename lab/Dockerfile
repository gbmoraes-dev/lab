FROM golang:1.27-alpine AS builder

ARG APP=worker

WORKDIR /app

COPY . .

RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /bin/app ./cmd/${APP}

RUN mkdir /logs

FROM scratch

COPY --from=builder /bin/app /app

COPY --from=builder --chown=10001:10001 /logs /logs

WORKDIR /logs

USER 10001:10001

ENTRYPOINT ["/app"]
