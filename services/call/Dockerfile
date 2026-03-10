FROM golang:1.24-alpine AS builder
WORKDIR /src
RUN apk add --no-cache git
COPY go.mod go.sum ./
RUN go mod download
COPY pkg ./pkg
COPY proto ./proto
COPY services/call ./services/call
WORKDIR /src/services/call
RUN CGO_ENABLED=0 go build -o /out/call ./

FROM alpine:3.20
WORKDIR /app
COPY --from=builder /out/call ./call
EXPOSE 9090
ENTRYPOINT ["/app/call"]
