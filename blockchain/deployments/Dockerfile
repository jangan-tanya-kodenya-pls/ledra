FROM golang:1.27-alpine AS builder

WORKDIR /src

COPY go.mod go.sum* ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /app/bin/ ./cmd/...

# Join the network as a validator from any OS that runs Docker (see docs/join-network.md).
# Placed before the final stage on purpose: the default build target stays the runtime image below.
FROM alpine:3.22 AS validator

RUN apk add --no-cache bash curl ca-certificates \
    && addgroup -S app \
    && adduser -S -G app app

WORKDIR /app

COPY --from=builder /app/bin/ /app/bin/
COPY --from=builder /src/deployments /app/deployments
COPY scripts/join-validator.sh /app/scripts/join-validator.sh

RUN mkdir -p /data && chown -R app:app /app /data

ENV IN_DOCKER=1 FOREGROUND=1 SKIP_BUILD=1 DATA_DIR=/data HTTP_PORT=9000 DNSSEED_FILE=/app/deployments/dnsseed.env
USER app
VOLUME /data
EXPOSE 9000
ENTRYPOINT ["/app/scripts/join-validator.sh"]
CMD ["up"]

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
