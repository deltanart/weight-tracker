#!/usr/bin/env bash
set -euo pipefail

REGISTRY_URL="codeberg.org"
USER_NAME="deltanart"
IMAGE_NAME="weight-tracker"
TAG="latest"
PLATFORMS="${PLATFORMS:-linux/amd64}"

FULL_IMAGE="${REGISTRY_URL}/${USER_NAME}/${IMAGE_NAME}:${TAG}"

docker buildx build \
  --platform "${PLATFORMS}" \
  --push \
  -t "${FULL_IMAGE}" \
  .

echo "Pushed: ${FULL_IMAGE}"
