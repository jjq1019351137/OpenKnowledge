# API-only image. Prefer deploy/Dockerfile (frontend + API) for private LAN deploy.
FROM golang:1.22-alpine AS build
WORKDIR /src
RUN apk add --no-cache git ca-certificates
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/openknowledge ./cmd/openknowledge

FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app
COPY --from=build /out/openknowledge /usr/local/bin/openknowledge
ENV OK_HOST=0.0.0.0
ENV OK_PORT=8080
ENV OK_DATA_DIR=/data
EXPOSE 8080
VOLUME ["/data"]
ENTRYPOINT ["openknowledge"]
CMD ["serve"]
