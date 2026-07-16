#!/usr/bin/env bash
set -euo pipefail

REGISTRY_URL="codeberg.org"
USER_NAME="deltanart"
IMAGE_NAME="weight-tracker"
TAG="v0.2.2"
PLATFORMS="${PLATFORMS:-linux/arm64}"
BUILDER_NAME="${BUILDER_NAME:-multiarch}"

FULL_IMAGE="${REGISTRY_URL}/${USER_NAME}/${IMAGE_NAME}:${TAG}"
FULL_IMAGE_LATEST="${REGISTRY_URL}/${USER_NAME}/${IMAGE_NAME}:latest"

if docker buildx inspect "${BUILDER_NAME}" >/dev/null 2>&1; then
  docker buildx use "${BUILDER_NAME}"
else
  echo "Builder '${BUILDER_NAME}' does not exist, creating..."
  docker buildx create --name "${BUILDER_NAME}" --driver docker-container --use
  docker buildx inspect --bootstrap
fi

docker buildx build \
  --platform "${PLATFORMS}" \
  --push \
  -t "${FULL_IMAGE}" \
  -t "${FULL_IMAGE_LATEST}" \
  .

echo "Pushed: ${FULL_IMAGE}"
