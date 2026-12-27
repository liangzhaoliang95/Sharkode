#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
tag=${1:?请指定镜像版本，例如 v1}
platform=${PLATFORM:-linux/amd64}
registry=docker.geekz.cn:81
python3 prepare.py
src=../build/self-host-src
docker buildx build --platform "$platform" --push \
  -t "$registry/sharkode-core:$tag" -f "$src/deploy/Dockerfile" "$src"
docker buildx build --platform "$platform" --push \
  -t "$registry/sharkode-relay:$tag" "$src/Relay"
printf '两份镜像均已推送，请在服务器 .env 设置 IMAGE_TAG=%s\n' "$tag"
