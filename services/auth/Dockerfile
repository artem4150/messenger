FROM golang:1.24-alpine AS builder
WORKDIR /src
RUN apk add --no-cache git
COPY go.mod go.sum ./
RUN go mod download
COPY pkg ./pkg
COPY proto ./proto
COPY services/auth ./services/auth
WORKDIR /src/services/auth
RUN CGO_ENABLED=0 go build -o /out/auth ./

FROM alpine:3.20
WORKDIR /app
COPY --from=builder /out/auth ./auth
EXPOSE 9090
ENTRYPOINT ["/app/auth"]
