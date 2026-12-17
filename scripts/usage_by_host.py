#!/usr/bin/env python3
"""Print stored usage broken down by month and by machine.

Each event carries the hostname of the machine that recorded it, so after
merging two machines' histories this is what shows whether each machine's
contribution survived intact.

    python3 usage_by_host.py [usage-dir]

Defaults to the usage directory of the standard data location, or of
DECADE_DATA_DIR when that is set.
"""

import json
import os
import sys
from pathlib import Path


def default_usage_dir():
    data_dir = os.environ.get("DECADE_DATA_DIR", "").strip()
    if not data_dir:
        data_dir = os.path.join(
            Path.home(), "Library", "Application Support", "Decade"
        )
    return Path(data_dir) / "usage"


def main():
    usage_dir = Path(sys.argv[1]).expanduser() if len(sys.argv) > 1 else default_usage_dir()
    if not usage_dir.is_dir():
        raise SystemExit(f"usage directory not found: {usage_dir}")

    by_month = {}
    by_host = {}
    for path in sorted(usage_dir.glob("*.json")):
        with open(path, encoding="utf-8") as handle:
            shard = json.load(handle)
        events = shard.get("events") or []
        month = shard.get("month") or path.stem
        cost = sum(e.get("estimated_cost_cents", 0) for e in events)
        by_month[month] = (len(events), cost)
        for event in events:
            host = event.get("hostname") or "(unset)"
            entry = by_host.setdefault(host, [0, 0])
            entry[0] += 1
            entry[1] += event.get("estimated_cost_cents", 0)

    print(f"{usage_dir}\n")
    print(f"{'month':<10}{'events':>9}{'cost':>14}")
    total_events = total_cost = 0
    for month in sorted(by_month):
        count, cost = by_month[month]
        total_events += count
        total_cost += cost
        print(f"{month:<10}{count:>9}{cost / 100:>14,.2f}")
    print(f"{'total':<10}{total_events:>9}{total_cost / 100:>14,.2f}\n")

    print(f"{'machine':<24}{'events':>9}{'cost':>14}")
    for host in sorted(by_host):
        count, cost = by_host[host]
        print(f"{host:<24}{count:>9}{cost / 100:>14,.2f}")


if __name__ == "__main__":
    main()
