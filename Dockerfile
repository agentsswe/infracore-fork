FROM golang:1.23-alpine AS builder

WORKDIR /infracore

COPY go.mod go.sum ./
RUN go mod download

RUN apk add make git

COPY . .

RUN go mod tidy && make build

FROM alpine:latest

WORKDIR /

COPY --from=builder /infracore/infracore .
COPY config.yaml .
COPY migrations ./migrations

ENTRYPOINT [ "./infracore" ]
