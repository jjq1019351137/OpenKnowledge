#!/usr/bin/env bash
# Deploy OpenKnowledge from GHCR with docker run.
# Usage: ./run.sh [v1.0.2|latest]
set -euo pipefail

TAG="${1:-v1.0.2}"
# Default Docker Hub; override: REGISTRY=ghcr.io/jjq1019351137 ./run.sh
REGISTRY="${REGISTRY:-jjq19920608}"
IMAGE="${REGISTRY}/openknowledge:${TAG}"
NAME="openknowledge"
ROOT="$(cd "$(dirname "$0")" && pwd)"
DATA_DIR="${ROOT}/data"

mkdir -p "${DATA_DIR}"

echo "==> Pull ${IMAGE}"
docker pull "${IMAGE}"

if docker ps -a --format '{{.Names}}' | grep -qx "${NAME}"; then
  echo "==> Remove existing container ${NAME}"
  docker rm -f "${NAME}" >/dev/null
fi

echo "==> Run ${NAME}"
docker run -d \
  --name "${NAME}" \
  --restart unless-stopped \
  -p 8080:8080 \
  -e OK_HOST=0.0.0.0 \
  -e OK_PORT=8080 \
  -e OK_DATA_DIR=/data \
  -e OK_STATIC_DIR=/app/web \
  -e OK_BUSY_TIMEOUT_MS=5000 \
  -e OK_BACKUP_RETAIN=10 \
  -v "${DATA_DIR}:/data" \
  "${IMAGE}"

echo "==> Health"
sleep 2
curl -sf "http://127.0.0.1:8080/api/v1/health" && echo || echo "(health not ready yet; check: docker logs ${NAME})"

echo
echo "Create API key:"
echo "  docker exec -it ${NAME} openknowledge key create --device docker --platform linux"
echo "Open: http://127.0.0.1:8080/"
echo "Data: ${DATA_DIR}"
