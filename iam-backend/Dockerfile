FROM golang:1.25-alpine AS builder
WORKDIR /app
COPY go.mod .
COPY go.sum .
RUN go env -w GOFLAGS=-mod=mod
RUN go mod download
COPY . .
RUN go build -o /iam-backend ./main.go

FROM alpine:3.18
RUN apk add --no-cache ca-certificates
COPY --from=builder /iam-backend /usr/local/bin/iam-backend
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/iam-backend"]
