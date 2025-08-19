FROM alpine:latest

WORKDIR /

COPY infracore .
COPY config.yaml .
COPY migrations ./migrations

ENTRYPOINT [ "./infracore" ]
