#!/usr/bin/env bash
# 端到端冒烟：真起二进制、真连 PostgreSQL、真打 HTTP。
#
# 用法：
#   DATABASE_URL=postgres://interview:interview@127.0.0.1:5432/interview_local?sslmode=disable \
#     bash backend/scripts/smoke.sh
#
# 输出是一份可复现的文本记录（不是截图）：每一步的请求与断言结果都打出来，
# 失败即非零退出。产物见 backend/screenshots/smoke-pg.txt。
set -uo pipefail

HERE="$(cd "$(dirname "$0")/.." && pwd)"
cd "$HERE"

: "${DATABASE_URL:=postgres://interview:interview@127.0.0.1:5432/interview_local?sslmode=disable}"
PORT="${SMOKE_PORT:-39117}"
BASE="http://127.0.0.1:$PORT"
LOG="$(mktemp -t interview-smoke-XXXXXX.log)"
PIDFILE="$(mktemp -t interview-smoke-XXXXXX.pid)"
FAIL=0

say()  { printf '%s\n' "$*"; }
step() { printf '\n=== %s ===\n' "$*"; }
ok()   { printf '  PASS  %s\n' "$*"; }
bad()  { printf '  FAIL  %s\n' "$*"; FAIL=$((FAIL+1)); }

cleanup() {
  if [[ -f "$PIDFILE" ]]; then
    local pid; pid="$(cat "$PIDFILE")"
    if kill -0 "$pid" 2>/dev/null; then
      kill -TERM "$pid" 2>/dev/null
      for _ in $(seq 1 50); do kill -0 "$pid" 2>/dev/null || break; sleep 0.1; done
      kill -KILL "$pid" 2>/dev/null
    fi
  fi
  rm -f "$PIDFILE"
}
trap cleanup EXIT

# jget <json> <python 表达式，变量名 d>
jget() { python3 -c 'import json,sys; d=json.loads(sys.argv[1]); print(eval(sys.argv[2]))' "$1" "$2" 2>/dev/null; }

# code <method> <path> [json-body] → 打印 "状态码<TAB>响应体"
req() {
  local method="$1" path="$2" body="${3:-}"
  if [[ -n "$body" ]]; then
    curl -sS -o /tmp/smoke-body.$$ -w '%{http_code}' -X "$method" \
      -H 'Content-Type: application/json' -d "$body" "$BASE$path"
  else
    curl -sS -o /tmp/smoke-body.$$ -w '%{http_code}' -X "$method" "$BASE$path"
  fi
  printf '\t'
  cat /tmp/smoke-body.$$
  rm -f /tmp/smoke-body.$$
}

say "interview-server 端到端冒烟"
say "  二进制：$HERE/interview-server"
say "  数据库：$(printf '%s' "$DATABASE_URL" | sed -E 's#://[^@]*@#://***@#')"
say "  端口：  $PORT"

step "构建"
if [[ ! -x ./interview-server ]]; then
  say "  二进制缺失，SKIP_WEB=1 bash build.sh"
  SKIP_WEB=1 bash ./build.sh >/tmp/smoke-build.$$ 2>&1 || { bad "构建失败"; tail -20 /tmp/smoke-build.$$; exit 1; }
  rm -f /tmp/smoke-build.$$
fi
ok "二进制就绪 $(file -b ./interview-server | cut -c1-60)"

step "启动"
DATABASE_URL="$DATABASE_URL" LISTEN_ADDR="127.0.0.1:$PORT" \
  RUNTIME_CONFIG_FILE="$(mktemp -t interview-rc-XXXXXX.json)" \
  ./interview-server >"$LOG" 2>&1 &
echo $! >"$PIDFILE"
say "  pid=$(cat "$PIDFILE")  日志=$LOG"

ready=0
for _ in $(seq 1 100); do
  if curl -fsS "$BASE/healthz" >/dev/null 2>&1; then ready=1; break; fi
  sleep 0.1
done
if [[ "$ready" == 1 ]]; then ok "healthz 就绪"; else bad "服务未在 10s 内就绪"; tail -30 "$LOG"; exit 1; fi

step "healthz（真探数据库）"
out="$(req GET /healthz)"
code="${out%%$'\t'*}"; body="${out#*$'\t'}"
say "  GET /healthz → $code"
say "  $body"
[[ "$code" == 200 ]] && ok "状态码 200" || bad "状态码 $code"
[[ "$(jget "$body" 'd["db_ok"]')" == True ]] && ok "db_ok=true" || bad "db_ok 不为 true"
[[ "$(jget "$body" 'd["db"]')" != *"@"* ]] && ok "连接串已脱敏（无用户名）" || bad "连接串泄露用户名"

step "metrics（Prometheus 文本格式）"
code="$(curl -sS -o /tmp/smoke-metrics.$$ -w '%{http_code}' "$BASE/metrics")"
if [[ "$code" == 200 ]] && grep -q 'interview_http_requests_total{' /tmp/smoke-metrics.$$ \
   && grep -q 'interview_db_up 1' /tmp/smoke-metrics.$$; then
  ok "GET /metrics → 200，含 http 计数与 db_up"
else
  bad "GET /metrics → $code"
fi
rm -f /tmp/smoke-metrics.$$

step "嵌入的前端产物"
code="$(curl -sS -o /tmp/smoke-index.$$ -w '%{http_code}' "$BASE/")"
if [[ "$code" == 200 ]] && grep -qi '<html' /tmp/smoke-index.$$; then
  ok "GET / → 200 且返回 HTML（$(wc -c </tmp/smoke-index.$$) 字节）"
else
  bad "GET / → $code"
fi
rm -f /tmp/smoke-index.$$

step "SPA 兜底"
code="$(curl -sS -o /dev/null -w '%{http_code}' "$BASE/room/does-not-exist")"
[[ "$code" == 200 ]] && ok "GET /room/does-not-exist → 200（回 index.html）" || bad "SPA 兜底 → $code"

step "头像目录"
out="$(req GET /api/avatars)"
code="${out%%$'\t'*}"; body="${out#*$'\t'}"
[[ "$code" == 200 ]] && ok "GET /api/avatars → 200（$(printf '%s' "$body" | wc -c) 字节）" || bad "GET /api/avatars → $code"

step "会话 CRUD"
WALLET="0x$(printf 'ab%.0s' $(seq 1 20))"
out="$(req POST /api/session "{\"company\":\"冒烟公司\",\"job_title\":\"后端工程师\",\"topic\":\"冒烟题目\",\"wallet_address\":\"$WALLET\",\"voice_enabled\":true,\"roles\":[]}")"
code="${out%%$'\t'*}"; body="${out#*$'\t'}"
SID="$(jget "$body" 'd["id"]')"
if [[ "$code" == 200 && -n "$SID" ]]; then ok "POST /api/session → 200 id=$SID"; else bad "POST /api/session → $code $body"; exit 1; fi

out="$(req GET "/api/session?wallet_address=$WALLET")"
code="${out%%$'\t'*}"; body="${out#*$'\t'}"
n="$(jget "$body" 'len(d)')"
[[ "$code" == 200 && "$n" == 1 ]] && ok "GET /api/session?wallet_address=… → 200，1 条" || bad "钱包列表 → $code n=$n"

out="$(req GET "/api/sessions/$SID")"
code="${out%%$'\t'*}"
[[ "$code" == 200 ]] && ok "GET /api/sessions/$SID → 200" || bad "会话详情 → $code"

step "转写 / 事件 / 视觉"
out="$(req POST /api/message "{\"session_id\":$SID,\"speaker\":\"user\",\"speaker_name\":\"陈明\",\"message\":\"我先定个框架\"}")"
[[ "${out%%$'\t'*}" == 200 ]] && ok "POST /api/message → 200" || bad "POST /api/message → ${out%%$'\t'*}"

out="$(req POST /api/events "{\"session_id\":$SID,\"events\":[{\"event_type\":\"speak_grant\",\"actor\":\"user\",\"target\":\"\",\"timestamp_ms\":1000},{\"event_type\":\"bogus\",\"actor\":\"x\",\"target\":\"\",\"timestamp_ms\":2000}]}")"
[[ "${out%%$'\t'*}" == 200 ]] && ok "POST /api/events → 200" || bad "POST /api/events → ${out%%$'\t'*}"

out="$(req GET "/api/events?session_id=$SID")"
code="${out%%$'\t'*}"; body="${out#*$'\t'}"
n="$(jget "$body" 'len(d)')"
[[ "$code" == 200 && "$n" == 1 ]] && ok "GET /api/events → 200，非法 event_type 已过滤（1 条）" || bad "事件列表 → $code n=$n"

out="$(req POST "/api/sessions/$SID/visual" '{"rows":[{"timestamp_ms":1000,"eye_contact":0.8,"emotion":"neutral","head_pose":{"pitch":1,"yaw":2,"roll":3},"engagement":0.9}]}')"
[[ "${out%%$'\t'*}" == 200 ]] && ok "POST /api/sessions/$SID/visual → 200" || bad "视觉 → ${out%%$'\t'*}"

step "报告"
out="$(req POST /api/feedback "{\"session_id\":$SID,\"overall_score\":85,\"dimension_scores\":{\"content\":80},\"suggestions\":[\"多说数据\"]}")"
[[ "${out%%$'\t'*}" == 200 ]] && ok "POST /api/feedback → 200" || bad "POST /api/feedback → ${out%%$'\t'*}"

out="$(req GET "/api/sessions/$SID/report")"
code="${out%%$'\t'*}"; body="${out#*$'\t'}"
score="$(jget "$body" 'd["overall_score"]')"
[[ "$code" == 200 && "$(jget "$body" 'float(d["overall_score"]) == 85.0')" == True ]] && ok "GET /api/sessions/$SID/report → 200 overall_score=85" || bad "报告 → $code score=$score"

step "状态迁移"
out="$(req PUT /api/session "{\"session_id\":$SID,\"status\":\"FINISHED\"}")"
code="${out%%$'\t'*}"; body="${out#*$'\t'}"
[[ "$code" == 200 && "$(jget "$body" 'd["ended_at"] is not None')" == True ]] && ok "PUT /api/session FINISHED → 200 且写了 ended_at" || bad "FINISHED → $code $body"

step "级联删除"
out="$(req DELETE "/api/sessions/$SID")"
[[ "${out%%$'\t'*}" == 200 ]] && ok "DELETE /api/sessions/$SID → 200" || bad "删除 → ${out%%$'\t'*}"
out="$(req GET "/api/sessions/$SID")"
[[ "${out%%$'\t'*}" == 404 ]] && ok "删除后详情 → 404" || bad "删除后详情 → ${out%%$'\t'*}"
out="$(req GET "/api/message?session_id=$SID")"
[[ "$(jget "${out#*$'\t'}" 'len(d)')" == 0 ]] && ok "删除后转写无残留" || bad "删除后转写残留"
out="$(req GET "/api/events?session_id=$SID")"
[[ "$(jget "${out#*$'\t'}" 'len(d)')" == 0 ]] && ok "删除后事件无残留" || bad "删除后事件残留"

step "优雅停机"
pid="$(cat "$PIDFILE")"
kill -TERM "$pid"
for _ in $(seq 1 100); do kill -0 "$pid" 2>/dev/null || break; sleep 0.1; done
if kill -0 "$pid" 2>/dev/null; then
  bad "SIGTERM 后 10s 未退出"
else
  ok "SIGTERM 后已退出"
fi
rm -f "$PIDFILE"
if grep -q '组提交已排空' "$LOG"; then ok "组提交队列已排空（无丢数据）"; else bad "未见组提交排空日志"; fi
if grep -q 'interview-server 已退出' "$LOG"; then ok "退出日志完整"; else bad "退出日志缺失"; fi

step "服务端日志（尾部）"
tail -12 "$LOG" | sed 's/^/  /'

printf '\n'
if [[ "$FAIL" == 0 ]]; then
  say "结果：全部通过"
  exit 0
fi
say "结果：$FAIL 项失败"
exit 1
