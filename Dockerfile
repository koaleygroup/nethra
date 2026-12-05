FROM golang:1.27 AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -o /out/nethra ./cmd/nethra

FROM alpine:3.22
RUN apk add --no-cache ca-certificates

WORKDIR /app
COPY --from=builder /out/nethra /usr/local/bin/nethra

ENTRYPOINT ["/usr/local/bin/nethra"]
