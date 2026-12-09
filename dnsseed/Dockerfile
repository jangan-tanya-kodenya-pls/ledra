FROM golang:1.27-alpine AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /dnsseed .

FROM alpine:3.22
RUN addgroup -S app && adduser -S -G app app
COPY --from=builder /dnsseed /usr/local/bin/dnsseed
USER app
EXPOSE 5353/udp
ENTRYPOINT ["/usr/local/bin/dnsseed"]
