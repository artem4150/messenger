FROM golang:1.24-alpine AS builder
WORKDIR /src
RUN apk add --no-cache git
COPY go.mod go.sum ./
RUN go mod download
COPY pkg ./pkg
COPY proto ./proto
COPY services/chat ./services/chat
WORKDIR /src/services/chat
RUN CGO_ENABLED=0 go build -o /out/chat ./

FROM alpine:3.20
WORKDIR /app
COPY --from=builder /out/chat ./chat
EXPOSE 9090
ENTRYPOINT ["/app/chat"]
