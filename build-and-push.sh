#!/usr/bin/env bash
set -euo pipefail

REGISTRY_URL="codeberg.org"
USER_NAME="deltanart"
IMAGE_NAME="weight-tracker"
TAG="v0.2.1"
PLATFORMS="${PLATFORMS:-linux/amd64}"

FULL_IMAGE="${REGISTRY_URL}/${USER_NAME}/${IMAGE_NAME}:${TAG}"
FULL_IMAGE_LATEST="${REGISTRY_URL}/${USER_NAME}/${IMAGE_NAME}:latest"

docker buildx build \
  --platform "${PLATFORMS}" \
  --push \
  -t "${FULL_IMAGE}" \
  -t "${FULL_IMAGE_LATEST}" \
  .

echo "Pushed: ${FULL_IMAGE}"
