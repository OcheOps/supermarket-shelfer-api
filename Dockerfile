FROM golang:1.25.7-alpine AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /shelfer-api ./cmd/api

FROM alpine:3.19

RUN apk --no-cache add ca-certificates

COPY --from=builder /shelfer-api /shelfer-api
COPY migrations /migrations

EXPOSE 8080

ENTRYPOINT ["/shelfer-api"]
