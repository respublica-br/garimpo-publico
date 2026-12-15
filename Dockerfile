FROM golang:1.24-alpine AS builder

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/garimpo ./cmd/garimpo

FROM alpine:3.21

RUN apk add --no-cache ca-certificates tzdata
COPY --from=builder /out/garimpo /usr/local/bin/garimpo

WORKDIR /app
EXPOSE 8080

ENTRYPOINT ["/usr/local/bin/garimpo"]
CMD ["serve"]
