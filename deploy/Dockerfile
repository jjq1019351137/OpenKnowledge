# Full image: Vue SPA + Go API (served together on :8080).
# Build context must be repository root.

FROM node:22-alpine AS frontend
WORKDIR /web
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci
COPY frontend/ ./
RUN npm run build

FROM golang:1.22-alpine AS backend
WORKDIR /src
RUN apk add --no-cache git ca-certificates
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
RUN CGO_ENABLED=0 go build -o /out/openknowledge ./cmd/openknowledge

FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app
COPY --from=backend /out/openknowledge /usr/local/bin/openknowledge
COPY --from=frontend /web/dist /app/web
ENV OK_HOST=0.0.0.0
ENV OK_PORT=8080
ENV OK_DATA_DIR=/data
ENV OK_STATIC_DIR=/app/web
EXPOSE 8080
VOLUME ["/data"]
ENTRYPOINT ["openknowledge"]
CMD ["serve"]
