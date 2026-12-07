#!/usr/bin/env bash
#
# scrub-check.sh — privacy gate for a COMPRESSED cast (run after
# compress-cast.py, which already redacts e-mail addresses byte-level).
#
# Exports the cast to plain text (the final screen plus scrollback), replays
# it to collect every screen line that was ever drawn (including a permission
# dialog a later redraw erased), and greps both and the cast file with a
# zero-tolerance denylist. Any hit blocks the take. Always eyeball the exported text once per selected take — the
# denylist catches credentials and identity, not judgment calls.
#
# Usage: scrub-check.sh <compressed-cast>
set -euo pipefail

CAST="${1:?usage: scrub-check.sh <compressed-cast>}"
TXT="${CAST%.cast}.txt"
RAW="${CAST%.cast}.raw.txt"
DEMO_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)

DENYLIST=(
  "gmail"
  "Bearer "
  "eyJ"                # JWT prefix
  "Authorization"
  "SUPERVISOR_TOKEN"
  "password"
)

# Identity terms (account names, family names, street …) must never live in
# the repo — the denylist would otherwise publish what it protects. Keep one
# fixed-string pattern per line in the untracked scripts/demo/denylist.local.
if [[ -f "$DEMO_DIR/denylist.local" ]]; then
  while IFS= read -r pat; do
    [[ -n "$pat" && "$pat" != \#* ]] && DENYLIST+=("$pat")
  done < "$DEMO_DIR/denylist.local"
else
  echo "WARNING: $DEMO_DIR/denylist.local missing — identity terms are NOT checked." >&2
  echo "Create it with your account/family/location strings before a real take." >&2
fi

asciinema convert -f txt --overwrite "$CAST" "$TXT"

fail=0
# Replays every drawn byte on a terminal of the cast's size: RAW gets each
# screen line as it was ever drawn (a dialog a later redraw erased too), and
# each screen state is also checked with whitespace and box-drawing removed,
# so a pattern that a box or a line wrap split still counts.
if ! python3 - "$CAST" "$RAW" "${DENYLIST[@]}" <<'PY'
import json, re, sys
try:
    import pyte
except ImportError:
    sys.exit("scrub-check.sh needs the 'pyte' package: python3 -m pip install pyte")
cast, raw, patterns = sys.argv[1], sys.argv[2], sys.argv[3:]
with open(cast) as f:
    header, *events = [json.loads(line) for line in f if line.strip()]
cols, rows = header.get("width", 106), header.get("height", 21)
screen = pyte.Screen(cols, rows)
stream = pyte.Stream(screen)
squash = lambda text: re.sub(r"[\s\u2500-\u257f]", "", text).casefold()
wanted = {pat: squash(pat) for pat in patterns if squash(pat)}
lines, hits = {}, {}
for event in events:
    if event[1] != "o":
        continue
    stream.feed(event[2])
    if not screen.dirty:
        continue
    for y in sorted(screen.dirty):
        lines.setdefault("".join(screen.buffer[y][x].data for x in range(cols)).rstrip(), None)
    screen.dirty.clear()
    flat = squash("".join("".join(screen.buffer[y][x].data for x in range(cols)) for y in range(rows)))
    for pat, needle in wanted.items():
        if pat not in hits and needle in flat:
            at = flat.index(needle)
            hits[pat] = f"{event[0]:.1f}s: ...{flat[max(0, at - 40):at + len(needle) + 40]}..."
with open(raw, "w") as f:
    f.write("\n".join(lines) + "\n")
for pat, where in hits.items():
    print(f"DENYLIST HIT [{pat}] on screen at {where}", file=sys.stderr)
sys.exit(1 if hits else 0)
PY
then
  fail=1
fi

# The cast file itself too: window titles and link targets (OSC) are never
# drawn, but a committed cast publishes them.
for pat in "${DENYLIST[@]}"; do
  if hits=$(grep -inF "$pat" "$TXT" "$RAW" "$CAST"); then
    echo "DENYLIST HIT [$pat]:" >&2
    printf '%s\n' "$hits" | cut -c1-300 | head -5 >&2 || true
    fail=1
  fi
done

# Token-level, not line-level: a line holding both the allowed redacted
# address and a second leaked address must still fail.
if hits=$(grep -oinE "[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}" "$TXT" "$RAW" "$CAST" | grep -ivF "demo@example.com"); then
  echo "E-MAIL LEAK (redaction failed):" >&2
  printf '%s\n' "$hits" | cut -c1-300 | head -5 >&2 || true
  fail=1
fi

if (( fail )); then
  echo "SCRUB FAILED: $CAST — do not use this take." >&2
  exit 1
fi

echo "Scrub OK: $CAST"
echo "Reminder: eyeball $TXT once (names, addresses, anything sensitive)."
