FROM golang:1.27.4-alpine AS builder

WORKDIR /src

# the Go module lives in load-management/
COPY load-management/ .

RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -o /out/api ./cmd/api

FROM alpine:3.22

RUN apk add --no-cache curl ca-certificates && adduser -D -u 10001 app

COPY --from=builder /out/api /app/api
COPY --chown=app:app load-management/configs /app/configs

WORKDIR /app
USER app
EXPOSE 8000

CMD ["/app/api"]
