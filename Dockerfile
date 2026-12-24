FROM node:22-alpine AS site
WORKDIR /web
COPY web/package*.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM golang:1.25-alpine AS servidor
WORKDIR /app
COPY . .
COPY --from=site /web/dist ./web/dist
RUN CGO_ENABLED=0 go build -o /reservas .

FROM alpine:3.22
RUN apk add --no-cache ca-certificates && adduser -D igreja && mkdir -p /dados/log && chown -R igreja /dados
USER igreja
WORKDIR /dados
ENV PASTA_LOG=/dados/log
COPY --from=servidor /reservas /usr/local/bin/reservas
EXPOSE 8080
CMD ["reservas"]
