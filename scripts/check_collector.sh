#!/bin/bash
# Offline round trip from a synthetic monthly shard to the v2 snapshot.
set -euo pipefail
mkdir -p bin
DECADE_DATA_DIR="$(mktemp -d "$PWD/bin/offline-XXXXXX")"
export DECADE_DATA_DIR
cd "$DECADE_DATA_DIR"
mkdir usage
cat >usage/2026-05.json <<'JSON'
{"schema_version":2,"month":"2026-05","updated_at":"2026-05-12T12:00:00Z","events":[
  {"event_id":"codex:1","source":"codex","model":"gpt","timestamp":"2026-05-12T12:00:00Z","input_tokens":123,"output_tokens":45}
]}
JSON
echo '{"schema_version":14,"refresh_seconds":600,"unknown":"retained"}' >settings.json
"$1" snapshot
cmp usage/2026-05.json pre-native-v1/usage/2026-05.json
cmp settings.json pre-native-v1/settings.json
test "$(plutil -extract periods.all.totals.total raw snapshot-cache.json)" = 168
echo "Offline collector and backup passed"
if [[ -n "${2:-}" ]]; then
    TOKI_OFFLINE_FIXTURE=1 TOKI_SAMPLE=0 "$2" --smoke
fi
