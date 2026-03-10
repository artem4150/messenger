FROM golang:1.24-alpine AS builder
WORKDIR /src
RUN apk add --no-cache git
COPY go.mod go.sum ./
RUN go mod download
COPY pkg ./pkg
COPY proto ./proto
COPY services/gateway ./services/gateway
WORKDIR /src/services/gateway
RUN CGO_ENABLED=0 go build -o /out/gateway ./

FROM alpine:3.20
WORKDIR /app
COPY --from=builder /out/gateway ./gateway
EXPOSE 8080
ENTRYPOINT ["/app/gateway"]
