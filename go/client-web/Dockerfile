FROM golang:1.24-alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /client-web ./client-web/

FROM alpine:3.21
RUN apk add --no-cache ca-certificates
COPY --from=builder /client-web /client-web
EXPOSE 4022
CMD ["/client-web"]
