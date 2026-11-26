#!/usr/bin/env bash
# ECS 侧部署脚本（由 GitHub Actions 通过 SSH 调用，也可手动执行）
#
# 职责：拉新镜像 → 启动 → 健康检查 → 失败自动回滚到上一个镜像
#
# 用法：
#   ./deploy.sh <image>:<tag> <commit-sha>
#
# 依赖：docker / docker compose v2；同目录下有 docker-compose.yml、Caddyfile、app.env

set -Eeuo pipefail

APP_DIR="${APP_DIR:-/opt/interview}"
HEALTH_URL="${HEALTH_URL:-http://127.0.0.1:3000/healthz}"
HEALTH_TIMEOUT="${HEALTH_TIMEOUT:-90}"

IMAGE="${1:?用法: deploy.sh <image>:<tag> <commit-sha>}"
COMMIT="${2:-unknown}"

cd "$APP_DIR"

if [[ ! -f deploy.env ]]; then
  echo "[deploy] deploy.env 不存在，从模板创建"
  cat > deploy.env <<'EOF'
APP_IMAGE=
GIT_COMMIT=
DOMAIN=:80
EOF
fi

# 记录当前镜像，作为回滚目标
PREV_IMAGE="$(grep -E '^APP_IMAGE=' deploy.env | cut -d= -f2- || true)"
echo "[deploy] previous image: ${PREV_IMAGE:-<none>}"
echo "[deploy] new image:      $IMAGE (commit $COMMIT)"

if [[ -n "$PREV_IMAGE" && "$PREV_IMAGE" != "$IMAGE" ]]; then
  echo "$PREV_IMAGE" > .previous_image
fi

set_env() {
  local key="$1" value="$2"
  if grep -qE "^${key}=" deploy.env; then
    sed -i.bak -E "s|^${key}=.*|${key}=${value}|" deploy.env && rm -f deploy.env.bak
  else
    echo "${key}=${value}" >> deploy.env
  fi
}

set_env APP_IMAGE "$IMAGE"
set_env GIT_COMMIT "$COMMIT"

# 大陆机房的 GHCR blob CDN 路由时好时坏（实测同一天 5KB/s 与 3.4MB/s 并存，
# 个别层反复 Retrying）。CI 已经用 docker save | ssh docker load 把镜像直灌进本机
# （见 deploy-ecs.yml「传输镜像」步骤）：镜像在本地就跳过 pull，不再赌网络。
# 手工部署 / 回滚时镜像不在本地，仍走 pull。
if docker image inspect "$IMAGE" >/dev/null 2>&1; then
  echo "[deploy] image already on host, skip pull: $IMAGE"
else
  echo "[deploy] pulling..."
  docker compose --env-file deploy.env pull app
fi

echo "[deploy] starting..."
# --no-deps：数据库与 Caddy 不在每次发布时重建，caddy 单独在首次部署时起
docker compose --env-file deploy.env up -d --no-deps app
# Caddyfile 是 bind mount：内容变了 caddy 不会自己 reload，compose 文件没变时
# up -d 也不重建容器——只改 Caddyfile 的部署会静默跑旧配置（default_sni 那次就
# 是这么漏的）。--force-recreate 保证每次部署吃到最新 Caddyfile；代价是每次
# 部署 caddy 弹跳一次（~1s，与 app 重建同一窗口，SSE 早已断开重连）。
docker compose --env-file deploy.env up -d --force-recreate caddy

wait_healthy() {
  local deadline=$((SECONDS + HEALTH_TIMEOUT))
  while (( SECONDS < deadline )); do
    # 容器内探测，绕开宿主网络与端口映射差异。
    # curl（Go 镜像运行时装了）：healthz 会真探数据库，掉线时 503 → curl 非 0。
    if docker compose --env-file deploy.env exec -T app \
         curl -fsS --max-time 5 "$HEALTH_URL" >/dev/null 2>&1; then
      return 0
    fi
    sleep 3
  done
  return 1
}

echo "[deploy] waiting for health (timeout ${HEALTH_TIMEOUT}s)..."
if wait_healthy; then
  echo "[deploy] ✅ healthy: $IMAGE"
  docker image prune -f --filter "until=168h" >/dev/null 2>&1 || true
  exit 0
fi

echo "[deploy] ❌ health check failed"
docker compose --env-file deploy.env logs --tail=120 app || true

if [[ -s .previous_image ]]; then
  ROLLBACK_IMAGE="$(cat .previous_image)"
  echo "[deploy] rolling back to $ROLLBACK_IMAGE"
  set_env APP_IMAGE "$ROLLBACK_IMAGE"
  docker compose --env-file deploy.env pull app || true
  docker compose --env-file deploy.env up -d --no-deps app || true
  if wait_healthy; then
    echo "[deploy] ↩️  rolled back and healthy again"
  else
    echo "[deploy] ‼️  rollback also unhealthy, manual intervention required"
  fi
else
  echo "[deploy] no previous image recorded, cannot roll back"
fi

exit 1
