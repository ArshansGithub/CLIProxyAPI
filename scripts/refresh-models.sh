#!/usr/bin/env bash
# Fetch the upstream model catalogs, show the diff against the embedded
# snapshot, and only overwrite after an explicit yes.
#
#   REF   upstream ref or commit to read (default refs/heads/main). Pin a commit
#         so the reviewed bytes are the applied bytes.
#   ONLY  space- or comma-separated model ids. Instead of replacing the snapshot,
#         add only these ids' rows from the remote files to the groups that
#         already exist here, and refuse if an id is already present. Use it when
#         the full remote files carry rows or fields this build's code predates.
set -euo pipefail
REF="${REF:-refs/heads/main}"
ONLY="${ONLY:-}"
BASE=https://raw.githubusercontent.com/router-for-me/models/$REF
DIR=internal/registry/models
TMP=$(mktemp -d)
for f in models.json codex_client_models.json; do
  curl -fsSL "$BASE/$f" -o "$TMP/$f"
  python3 -m json.tool "$TMP/$f" >/dev/null || { echo "$f is not valid JSON; aborting"; exit 1; }
done
if [ -n "$ONLY" ]; then
  # The scoped files are the embedded bytes plus the named rows, verbatim from
  # the remote; the python serialisation reproduces the embedded files byte for
  # byte, so the diff below shows only the additions.
  python3 - "$DIR" "$TMP" "$ONLY" <<'PY'
import json, sys
local_dir, remote_dir, only = sys.argv[1], sys.argv[2], sys.argv[3]
ids = {i for i in only.replace(',', ' ').split() if i}
found = set()
for name in ('models.json', 'codex_client_models.json'):
    raw = open(f'{local_dir}/{name}', encoding='utf-8').read()
    local = json.loads(raw)
    remote = json.load(open(f'{remote_dir}/{name}', encoding='utf-8'))
    for group, rows in remote.items():
        if not isinstance(rows, list):
            continue
        for row in rows:
            rid = row.get('id', row.get('slug'))
            if rid not in ids:
                continue
            if not isinstance(local.get(group), list):
                sys.exit(f'{name}: {rid} is in remote group {group!r}, which this build has no group for')
            if any(r.get('id', r.get('slug')) == rid for r in local[group]):
                sys.exit(f'{name}: {rid} is already in {group!r}; a scoped refresh only adds')
            local[group].append(row)
            found.add(rid)
    out = json.dumps(local, indent=2, ensure_ascii=False) + ('\n' if raw.endswith('\n') else '')
    open(f'{remote_dir}/{name}', 'w', encoding='utf-8').write(out)
missing = ids - found
if missing:
    sys.exit(f'not in the remote catalogs at this ref: {sorted(missing)}')
PY
fi
for f in models.json codex_client_models.json; do
  echo "=== diff $f (embedded → ${ONLY:+scoped }remote $REF) ==="
  diff -u "$DIR/$f" "$TMP/$f" || true
done
read -r -p "Apply these catalogs to the embedded snapshot? [y/N] " ans
[ "$ans" = "y" ] || { echo "aborted"; exit 1; }
cp "$TMP"/models.json "$TMP"/codex_client_models.json "$DIR/"
M=$(shasum -a 256 "$DIR/models.json" | cut -d' ' -f1)
C=$(shasum -a 256 "$DIR/codex_client_models.json" | cut -d' ' -f1)
NOW=$(date -u +%Y-%m-%dT%H:%M:%SZ)
# Only the two pins and the review date are rewritten; the devin pin and the
# record of earlier snapshots and fork adjustments stay.
python3 - "$DIR/MODELS_VERSION" "$M" "$C" "$NOW" "$BASE/" "${ONLY:-all}" <<'PY'
import sys
path, m, c, now, source, only = sys.argv[1:]
lines = open(path, encoding='utf-8').read().splitlines()
set_keys = {'models.json.sha256': m, 'codex_client_models.json.sha256': c, 'reviewed': now[:10]}
seen = set()
for i, line in enumerate(lines):
    key = line.split('=', 1)[0]
    if key in set_keys:
        lines[i] = f'{key}={set_keys[key]}'
        seen.add(key)
for key in set_keys:
    if key not in seen:
        lines.append(f'{key}={set_keys[key]}')
lines.append(f'refresh-{now}=source={source} only={only}')
open(path, 'w', encoding='utf-8').write('\n'.join(lines) + '\n')
PY
echo "updated; review with: git diff $DIR"
