#!/usr/bin/env python3
"""Fold one machine's usage shards into another's.

Both machines name their shards by month, so copying one set over the other
would overwrite the destination's own history. This unions them instead.

Rows are keyed by event_id, which the collector derives from a conflict key
that includes the hostname, so two machines never collide and the union is a
plain concatenation.

A collision means the same machine reported the same bucket or session twice,
which happens when a machine is exported again after further use: the bucket is
the same, its totals are just larger. Each collector report carries the running
total rather than a delta, so these are resolved the way the Go store resolves
them, by per-column maximum, never by adding. That makes merging idempotent and
safe to repeat.

    python3 merge_usage.py <incoming-usage-dir> <target-usage-dir>
"""

import json
import os
import shutil
import sys
import time
from pathlib import Path

SCHEMA_VERSION = 2

MAX_COLUMNS = (
    "input_tokens",
    "output_tokens",
    "cached_input_tokens",
    "cache_creation_input_tokens",
    "reasoning_output_tokens",
    "message_count",
    "user_message_count",
    "duration_seconds",
    "active_seconds",
)


def read_shard(path):
    with open(path, encoding="utf-8") as handle:
        shard = json.load(handle)
    version = shard.get("schema_version")
    if version != SCHEMA_VERSION:
        raise SystemExit(f"{path}: schema_version {version}, expected {SCHEMA_VERSION}")
    month = shard.get("month")
    if not month:
        raise SystemExit(f"{path}: no month field")
    return month, shard.get("events") or []


def load_dir(directory):
    months = {}
    if not directory.is_dir():
        return months
    for path in sorted(directory.glob("*.json")):
        month, events = read_shard(path)
        months.setdefault(month, []).extend(events)
    return months


TOKEN_COLUMNS = (
    "input_tokens",
    "output_tokens",
    "cached_input_tokens",
    "cache_creation_input_tokens",
    "reasoning_output_tokens",
)


def total_tokens(event):
    return sum(event.get(column, 0) for column in TOKEN_COLUMNS)


def combine(events):
    by_id = {}
    for event in events:
        event_id = event.get("event_id")
        if not event_id:
            continue
        current = by_id.get(event_id)
        if current is None:
            by_id[event_id] = dict(event)
            continue
        # Take the larger row as the base so its derived fields, cost above
        # all, stay consistent with its own token counts. The store recomputes
        # cost from the price catalog anyway, but nothing should depend on that.
        if total_tokens(event) > total_tokens(current):
            merged = dict(event)
            older = current
        else:
            merged = current
            older = event
        for column in MAX_COLUMNS:
            if older.get(column, 0) > merged.get(column, 0):
                merged[column] = older[column]
        by_id[event_id] = merged
    return sorted(by_id.values(), key=lambda e: (e.get("timestamp", ""), e["event_id"]))


def main():
    if len(sys.argv) != 3:
        raise SystemExit(__doc__)
    incoming = Path(sys.argv[1]).expanduser()
    target = Path(sys.argv[2]).expanduser()
    if not incoming.is_dir():
        raise SystemExit(f"incoming directory not found: {incoming}")
    target.mkdir(parents=True, exist_ok=True)

    incoming_months = load_dir(incoming)
    target_months = load_dir(target)

    if target_months:
        backup = target.with_name(f"{target.name}.backup-{time.strftime('%Y%m%d-%H%M%S')}")
        shutil.copytree(target, backup)
        print(f"backed up {target} to {backup}")

    now = time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime())
    for month in sorted(set(incoming_months) | set(target_months)):
        events = combine(incoming_months.get(month, []) + target_months.get(month, []))
        before = len(target_months.get(month, []))
        shard = {
            "schema_version": SCHEMA_VERSION,
            "month": month,
            "updated_at": now,
            "events": events,
        }
        path = target / f"{month}.json"
        tmp = path.with_suffix(".json.tmp")
        with open(tmp, "w", encoding="utf-8") as handle:
            json.dump(shard, handle, ensure_ascii=False)
        os.replace(tmp, path)
        print(f"{month}: {before} + {len(incoming_months.get(month, []))} -> {len(events)}")


if __name__ == "__main__":
    main()
