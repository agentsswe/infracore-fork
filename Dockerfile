FROM golang:1.25 AS builder

WORKDIR /infracore

COPY go.mod go.sum ./
RUN go mod download

RUN apt-get update && apt-get install -y make git

COPY . .

RUN CGO_ENABLED=0 make build

FROM alpine:latest

WORKDIR /

COPY --from=builder /infracore/infracore .
COPY config.yaml .
COPY migrations ./migrations

ENTRYPOINT [ "./infracore" ]
