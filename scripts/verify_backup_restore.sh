#!/usr/bin/env bash
set -euo pipefail

# Standalone backup, upgrade, and single-directory restore verification script (TASK-025).
# Uses isolated temporary directories and never modifies workspace data.

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
MODE="${1:-local}"

if [[ "$MODE" == "--docker" ]]; then
  command -v docker >/dev/null 2>&1 || { echo "docker is required for --docker mode"; exit 1; }
  echo "Running compose container rebuild verification..."
  docker compose -f "$ROOT_DIR/compose.yaml" pull
  docker compose -f "$ROOT_DIR/compose.yaml" up -d --force-recreate
  docker compose -f "$ROOT_DIR/compose.yaml" ps
  exit 0
fi

TMP_BASE="$(mktemp -d /tmp/wolves-recovery-XXXXXX)"
BIN_PATH="$TMP_BASE/wolves_blog"
DATA_A="$TMP_BASE/data-a"
DATA_B="$TMP_BASE/data-b"
BACKUP_DIR="$TMP_BASE/backup"
COOKIE_JAR="$TMP_BASE/cookies.txt"
PNG_FILE="$TMP_BASE/test.png"
PORT=18095
SRV_PID=""

cleanup() {
  if [[ -n "$SRV_PID" ]]; then
    kill "$SRV_PID" 2>/dev/null || true
    wait "$SRV_PID" 2>/dev/null || true
  fi
  rm -rf "$TMP_BASE"
}
trap cleanup EXIT

mkdir -p "$DATA_A" "$DATA_B" "$BACKUP_DIR"
printf '\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00\x1f\x15\xc4\x89\x00\x00\x00\nIDATx\x9cc\x00\x01\x00\x00\x05\x00\x01\r\n-\xb4\x00\x00\x00\x00IEND\xaeB`\x82' > "$PNG_FILE"
ORIG_SHA="$(sha256sum "$PNG_FILE" | awk '{print $1}')"

echo "[1/5] Building production server binary..."
(cd "$ROOT_DIR" && GOMAXPROCS=2 go build -o "$BIN_PATH" ./cmd/server)

start_server() {
  local data_dir="$1"
  local with_creds="$2"
  local log_file="$TMP_BASE/srv.log"
  if [[ "$with_creds" == "yes" ]]; then
    SITE_URL="http://127.0.0.1:$PORT" LOGIN_PATH="/recovery-gate" DATA_DIR="$data_dir" LISTEN_ADDR="127.0.0.1:$PORT" ADMIN_USER="evan" ADMIN_PASS="recovery-pass-123" "$BIN_PATH" >"$log_file" 2>&1 &
  else
    SITE_URL="http://127.0.0.1:$PORT" LOGIN_PATH="/recovery-gate" DATA_DIR="$data_dir" LISTEN_ADDR="127.0.0.1:$PORT" "$BIN_PATH" >"$log_file" 2>&1 &
  fi
  SRV_PID=$!
  for _ in $(seq 1 30); do
    if curl -s -o /dev/null "http://127.0.0.1:$PORT/assets/public/public.css"; then
      return 0
    fi
    sleep 0.2
  done
  cat "$log_file"
  return 1
}

stop_server() {
  if [[ -n "$SRV_PID" ]]; then
    kill -TERM "$SRV_PID"
    wait "$SRV_PID" || true
    SRV_PID=""
  fi
}

echo "[2/5] Starting initial instance and seeding state..."
start_server "$DATA_A" "yes"

LOGIN_RESP=$(curl -sS -c "$COOKIE_JAR" -H "Origin: http://127.0.0.1:$PORT" -H "Content-Type: application/json" \
  -d '{"username":"evan","password":"recovery-pass-123"}' \
  "http://127.0.0.1:$PORT/recovery-gate/api/login")
CSRF=$(printf '%s' "$LOGIN_RESP" | node -e 'const d=JSON.parse(require("fs").readFileSync(0,"utf8")); process.stdout.write(d.csrfToken);')

# Open site, upload PNG, publish post, increment guest view count, reorder cards, then switch to maintenance.
curl -sf -b "$COOKIE_JAR" -X PUT -H "Origin: http://127.0.0.1:$PORT" -H "X-CSRF-Token: $CSRF" -H "Content-Type: application/json" \
  -d '{"isOpen":true,"siteTitle":"Wolves Recovery","siteSubtitle":"Test","maintenanceTitle":"维护中","maintenanceNote":"恢复演练校验文案","maintenanceContact":""}' \
  "http://127.0.0.1:$PORT/recovery-gate/api/settings" >/dev/null

MEDIA_JSON=$(curl -sf -b "$COOKIE_JAR" -H "Origin: http://127.0.0.1:$PORT" -H "X-CSRF-Token: $CSRF" -F "file=@$PNG_FILE" \
  "http://127.0.0.1:$PORT/recovery-gate/api/media")
MEDIA_ID=$(printf '%s' "$MEDIA_JSON" | node -e 'const d=JSON.parse(require("fs").readFileSync(0,"utf8")); process.stdout.write(String(d.id));')

POST_JSON=$(curl -sf -b "$COOKIE_JAR" -H "Origin: http://127.0.0.1:$PORT" -H "X-CSRF-Token: $CSRF" -H "Content-Type: application/json" \
  -d "{\"slug\":\"recovery-post\",\"title\":\"灾备恢复验证\",\"bodyMd\":\"![pic](/media/$MEDIA_ID)\",\"coverMediaId\":$MEDIA_ID,\"visibility\":\"public\"}" \
  "http://127.0.0.1:$PORT/recovery-gate/api/posts")
POST_ID=$(printf '%s' "$POST_JSON" | node -e 'const d=JSON.parse(require("fs").readFileSync(0,"utf8")); process.stdout.write(String(d.id));')

curl -sf -H "Origin: http://127.0.0.1:$PORT" -H "Content-Type: application/json" \
  -d "{\"postId\":$POST_ID}" "http://127.0.0.1:$PORT/api/views" >/dev/null

CARDS_JSON=$(curl -sf -b "$COOKIE_JAR" "http://127.0.0.1:$PORT/recovery-gate/api/cards")
REVERSED_IDS=$(printf '%s' "$CARDS_JSON" | node -e 'const d=JSON.parse(require("fs").readFileSync(0,"utf8")); process.stdout.write(JSON.stringify(d.items.map(c=>c.id).reverse()));')
curl -sf -b "$COOKIE_JAR" -X PUT -H "Origin: http://127.0.0.1:$PORT" -H "X-CSRF-Token: $CSRF" -H "Content-Type: application/json" \
  -d "{\"ids\":$REVERSED_IDS}" "http://127.0.0.1:$PORT/recovery-gate/api/cards/reorder" >/dev/null

# Close site for maintenance before snapshot.
curl -sf -b "$COOKIE_JAR" -X PUT -H "Origin: http://127.0.0.1:$PORT" -H "X-CSRF-Token: $CSRF" -H "Content-Type: application/json" \
  -d '{"isOpen":false,"siteTitle":"Wolves Recovery","siteSubtitle":"Test","maintenanceTitle":"维护中","maintenanceNote":"恢复演练校验文案","maintenanceContact":""}' \
  "http://127.0.0.1:$PORT/recovery-gate/api/settings" >/dev/null

echo "[3/5] Stopping server cleanly and copying directory snapshot..."
stop_server
cp -a "$DATA_A/." "$BACKUP_DIR/"
cp -a "$BACKUP_DIR/." "$DATA_B/"

echo "[4/5] Starting fresh instance from restored directory without initial credentials..."
rm -f "$COOKIE_JAR"
start_server "$DATA_B" "no"

echo "[5/5] Verifying restored maintenance state, cards, post views, and media hash..."
MAINT_CODE=$(curl -s -o "$TMP_BASE/maint.html" -w "%{http_code}" "http://127.0.0.1:$PORT/")
if [[ "$MAINT_CODE" != "503" ]] || ! grep -q "恢复演练校验文案" "$TMP_BASE/maint.html"; then
  echo "Maintenance state mismatch after restore (code=$MAINT_CODE)"
  exit 1
fi

LOGIN2=$(curl -sf -c "$COOKIE_JAR" -H "Origin: http://127.0.0.1:$PORT" -H "Content-Type: application/json" \
  -d '{"username":"evan","password":"recovery-pass-123"}' \
  "http://127.0.0.1:$PORT/recovery-gate/api/login")
if ! printf '%s' "$LOGIN2" | grep -q "csrfToken"; then
  echo "Owner login failed after restore"
  exit 1
fi

CARDS_AFTER=$(curl -sf -b "$COOKIE_JAR" "http://127.0.0.1:$PORT/recovery-gate/api/cards" | node -e 'const d=JSON.parse(require("fs").readFileSync(0,"utf8")); process.stdout.write(JSON.stringify(d.items.map(c=>c.id)));')
if [[ "$CARDS_AFTER" != "$REVERSED_IDS" ]]; then
  echo "Card order mismatch after restore: got $CARDS_AFTER want $REVERSED_IDS"
  exit 1
fi

VIEWS_AFTER=$(curl -sf -b "$COOKIE_JAR" "http://127.0.0.1:$PORT/recovery-gate/api/posts/$POST_ID" | node -e 'const d=JSON.parse(require("fs").readFileSync(0,"utf8")); process.stdout.write(String(d.viewCount));')
if [[ "$VIEWS_AFTER" != "1" ]]; then
  echo "View count mismatch after restore: got $VIEWS_AFTER want 1"
  exit 1
fi

curl -sf -b "$COOKIE_JAR" -o "$TMP_BASE/restored.png" "http://127.0.0.1:$PORT/media/$MEDIA_ID"
RESTORED_SHA="$(sha256sum "$TMP_BASE/restored.png" | awk '{print $1}')"
if [[ "$RESTORED_SHA" != "$ORIG_SHA" ]]; then
  echo "Media SHA-256 mismatch: got $RESTORED_SHA want $ORIG_SHA"
  exit 1
fi

stop_server
echo "RECOVERY_VERIFICATION_OK (media=$MEDIA_ID sha=$RESTORED_SHA cards=$CARDS_AFTER views=$VIEWS_AFTER)"
