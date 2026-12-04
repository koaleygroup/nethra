FROM golang:1.27 AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -o /out/nethra ./cmd/nethra \
 && CGO_ENABLED=0 go build -o /out/nethra-agent ./cmd/nethra-agent \
 && CGO_ENABLED=0 go build -o /out/nethrad ./cmd/nethrad \
 && CGO_ENABLED=0 go build -o /out/nethra-hub ./cmd/nethra-hub

FROM alpine:3.22
RUN apk add --no-cache ca-certificates

WORKDIR /app
COPY --from=builder /out/* /usr/local/bin/

ENTRYPOINT ["/usr/local/bin/nethra"]
