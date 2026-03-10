FROM golang:1.24-alpine AS builder
WORKDIR /src
RUN apk add --no-cache git
COPY go.mod go.sum ./
RUN go mod download
COPY pkg ./pkg
COPY proto ./proto
COPY services/contacts ./services/contacts
WORKDIR /src/services/contacts
RUN CGO_ENABLED=0 go build -o /out/contacts ./

FROM alpine:3.20
WORKDIR /app
COPY --from=builder /out/contacts ./contacts
EXPOSE 9090
ENTRYPOINT ["/app/contacts"]
