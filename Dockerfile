FROM golang:1.27-alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go test ./...
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o releasefeed .

FROM alpine:3.25
WORKDIR /app
RUN apk add --no-cache tzdata
COPY --from=builder /app/releasefeed .
EXPOSE 880
CMD ["./releasefeed"]