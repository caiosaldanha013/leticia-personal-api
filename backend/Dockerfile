FROM golang:1.26-alpine AS build

WORKDIR /src

COPY Go/backend/go.mod ./
RUN go mod download

COPY Go/backend/ .
RUN CGO_ENABLED=0 GOOS=linux go build -o /app/leticia-personal-api ./cmd/server

FROM alpine:3.22

WORKDIR /app
COPY --from=build /app/leticia-personal-api /app/leticia-personal-api
COPY Go/img_treinos /seed_media/img_treinos
COPY Go/img_avaliacoes /seed_media/img_avaliacoes

EXPOSE 8080
CMD ["sh", "-c", "mkdir -p /app/img_treinos /app/img_avaliacoes; if [ -z \"$(ls -A /app/img_treinos 2>/dev/null)\" ]; then cp -a /seed_media/img_treinos/. /app/img_treinos/ 2>/dev/null || true; fi; if [ -z \"$(ls -A /app/img_avaliacoes 2>/dev/null)\" ]; then cp -a /seed_media/img_avaliacoes/. /app/img_avaliacoes/ 2>/dev/null || true; fi; exec /app/leticia-personal-api"]
