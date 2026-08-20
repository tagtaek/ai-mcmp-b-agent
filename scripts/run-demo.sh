#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
b_dir="$(cd "${script_dir}/.." && pwd)"
a_dir="${A_SOURCE_DIR:-/home/icns/taek/AI-MCMP-main}"
a_port="${A_DEMO_PORT:-18080}"
a_url="${A_BASE_URL:-http://127.0.0.1:${a_port}}"
observed_at="${DEMO_OBSERVED_AT:-2026-08-14T01:00:00Z}"
profile_path="${1:-${b_dir}/fixtures/demo/a-profile-candidates.json}"
temp_dir="$(mktemp -d)"
response_path="${temp_dir}/a-response.json"
server_log="${temp_dir}/a-server.log"
a_pid=""

cleanup() {
  if [[ -n "${a_pid}" ]]; then
    kill "${a_pid}" 2>/dev/null || true
    wait "${a_pid}" 2>/dev/null || true
  fi
  rm -rf "${temp_dir}"
}
trap cleanup EXIT

if ! curl -fsS "${a_url}/health" >/dev/null 2>&1; then
  (
    cd "${a_dir}"
    GOTOOLCHAIN=local go build -o "${temp_dir}/a-server" ./cmd/server
  )
  (
    cd "${a_dir}"
    exec env HOST=127.0.0.1 PORT="${a_port}" "${temp_dir}/a-server"
  ) >"${server_log}" 2>&1 &
  a_pid=$!

  for _ in $(seq 1 120); do
    if curl -fsS "${a_url}/health" >/dev/null 2>&1; then
      break
    fi
    if ! kill -0 "${a_pid}" 2>/dev/null; then
      echo "A server failed to start:" >&2
      sed -n '1,160p' "${server_log}" >&2
      exit 1
    fi
    sleep 0.25
  done
fi

if ! curl -fsS "${a_url}/health" >/dev/null 2>&1; then
  echo "A server did not become healthy at ${a_url}" >&2
  exit 1
fi

if ! curl -fsS \
  -X POST "${a_url}/select" \
  -H 'Content-Type: application/json' \
  --data-binary "@${profile_path}" \
  -o "${response_path}"; then
  if [[ -n "${a_pid}" ]]; then
    echo "A server log:" >&2
    sed -n '1,160p' "${server_log}" >&2
  fi
  exit 1
fi

cd "${b_dir}"
GOTOOLCHAIN=local go run ./cmd/demo-integration \
  --a-profile "${profile_path}" \
  --a-response "${response_path}" \
  --observed-at "${observed_at}"
