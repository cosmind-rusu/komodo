# Build stage
FROM golang:1.26.3-alpine AS builder

WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o komodo-server ./cmd/komodo-server

# Runtime stage
FROM alpine:latest

RUN apk --no-cache add ca-certificates

WORKDIR /app
COPY --from=builder /app/komodo-server /app/komodo-server

EXPOSE 7000 80 443 20000-20099

ENTRYPOINT ["/app/komodo-server"]
