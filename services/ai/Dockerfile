FROM golang:1.24-alpine AS builder
WORKDIR /src
RUN apk add --no-cache git
COPY go.mod go.sum ./
RUN go mod download
COPY pkg ./pkg
COPY proto ./proto
COPY services/ai ./services/ai
WORKDIR /src/services/ai
RUN CGO_ENABLED=0 go build -o /out/ai ./

FROM alpine:3.20
WORKDIR /app
COPY --from=builder /out/ai ./ai
EXPOSE 9090
ENTRYPOINT ["/app/ai"]
