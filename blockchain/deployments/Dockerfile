FROM golang:1.27-alpine AS builder

WORKDIR /src

COPY go.mod go.sum* ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /app/bin/ ./cmd/...

FROM alpine:3.22

RUN apk add --no-cache ca-certificates wget \
    && addgroup -S app \
    && adduser -S -G app app

WORKDIR /app

COPY --from=builder /app/bin/ /app/bin/
COPY --from=builder /src/deployments /app/deployments

RUN mkdir -p /data/uploads /data/blocks && chown -R app:app /app /data

USER app

CMD ["/app/bin/api"]
