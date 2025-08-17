FROM golang:1.25-alpine AS builder

WORKDIR /infracore

RUN apk add make git

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN make build

FROM alpine:latest

WORKDIR /

COPY --from=builder /infracore/infracore .
COPY config.yaml .
COPY migrations ./migrations

ENTRYPOINT [ "./infracore" ]
