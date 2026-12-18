# Toki Architecture

Toki is a native macOS menu bar application built with a strict separation between a lightweight **SwiftUI + AppKit frontend** and an **on-demand Go collector helper**. There is no embedded WebView, no local HTTP server, and no resident background Go daemon.

## High-Level Overview

```mermaid
flowchart LR
    subgraph UI["Toki.app (SwiftUI + AppKit)"]
        Status["StatusItemController\n& HotKeyController"]
        Panel["PanelController\n(NSPanel + NSHostingView)"]
        Model["AppModel\n(State, Themes, i18n)"]
        Data["TokiKit\n(TokiCore + TokiData)"]
        Proxy["DecadeGemini\n(Optional Proxy Module)"]
    end

    subgraph Collector["TokiCollector (Bundled Go Binary)"]
        CLI["cmd/toki-collector\n(refresh | scan | rebuild | snapshot)"]
        Agents["internal/agents\n(15+ Local Log Parsers)"]
        Providers["internal/providers\n(Quota Clients + AllowlistTransport)"]
        Pricing["internal/pricing\n(Dynamic Cost Catalog)"]
    end

    subgraph Disk["~/Library/Application Support/Decade/ (0700)"]
        Usage["usage/YYYY-MM.json\n(Cumulative Monthly Shards)"]
        Cache["collector/scan-cache.db\n(Incremental Parse Cache)"]
        Snap["snapshot-cache.json\n(Atomic v2 UI Snapshot)"]
        Quota["quota-cache.json\n(Sanitized Quota Cache)"]
    end

    Status --> Panel --> Model
    Model --> Data
    Model --> Proxy
    Data -- "reads snapshot" --> Snap
    Data -- "spawns on demand\n(single-flight)" --> CLI
    CLI --> Agents
    CLI --> Providers
    CLI --> Pricing
    Agents <--> Cache
    Agents --> Usage
    Providers --> Quota
    CLI -- "atomic write" --> Snap
    Proxy -- "stdin rules" --> PB["ProxyBridge CLI\n(Optional Per-App TCP 443)"]
```

## Module Breakdown

### 1. Native macOS App (`App/`)

The macOS target (`Toki.xcodeproj`) is an `.accessory` app that lives in the menu bar and hosts all UI natively:

- **Lifecycle (`App/Lifecycle/`)**:
  - `TokiApp.swift`: Single-instance enforcement, system wake and midnight/timezone rollover observers, and clean shutdown of collector/proxy child processes.
  - `AppModel.swift`: Central `@MainActor` `ObservableObject` owning dashboard state, active period/page navigation (`overview`, `insights`, `settings`, `proxy`), 8 visual themes, 11 languages, UserDefaults preferences (`native.preferences.v1`), and sample/read-only modes.
- **macOS Integration (`App/Mac/`)**:
  - `StatusItemController.swift`: Renders the monochrome menu bar icon and configurable live metrics (tokens, quota, combined, warning-only, or icon-only) plus context menu.
  - `PanelController.swift`: Manages a borderless, non-activating `NSPanel` supporting both anchored popover and persistent desktop floating modes. Prewarms layout off-screen and listens to macOS `DispatchSourceMemoryPressure` to evict the hosting view when hidden under memory pressure.
  - `HotKeyController.swift`, `PeriodPicker.swift`, `PageExport.swift`: Global keyboard shortcut registration, period selector, and full-height PNG export (`⇧⌘C`) including expanded sections.
- **Views (`App/Features/`, `App/Design/`)**:
  - SwiftUI views for `Overview`, `Insights`, `SettingsPage`, `Activity` (365-day scrollable heatmap), and `Charts` backed by `ChartCache`.

### 2. Shared Swift Package (`Packages/TokiKit/`)

- **`TokiCore`**: Pure value types and view-model logic (`Dashboard`, `Snapshot`, `Preferences`, `Insights`, `Timeline`, and built-in synthetic `Sample` fixtures).
- **`TokiData`**:
  - `SnapshotFileSource`: Reads and validates schema v2 `snapshot-cache.json` and `settings.json`.
  - `Collector` & `RefreshCoordinator`: Launches `Contents/Helpers/TokiCollector refresh` on demand in a single-flight background task, communicates strictly via exit codes (`0` success, `1` failed, `2` partial, `3` busy, `4` incompatible, `5` backupFailed, `6` timeout), and terminates cleanly on app exit.

### 3. On-Demand Go Collector (`cmd/toki-collector/`, `internal/`)

Compiled into a universal binary at `Toki.app/Contents/Helpers/TokiCollector` and invoked only when data is stale or manually refreshed:

- **Process Locking & Safety (`cmd/toki-collector/`, `internal/engine/`)**: Acquires an exclusive advisory file lock (`.toki-writer.lock`) so concurrent refreshes never corrupt local files, validates schema compatibility, and creates a one-time `pre-native-v1/` backup before first write.
- **Log Parsers (`internal/agents/`)**: Incremental parsers for 15+ local AI coding agents, backed by a SQLite scan cache (`collector/scan-cache.db`) to skip unchanged log files.
- **Quota Providers (`internal/providers/`, `internal/security/`)**: Fetches plan quotas via `AllowlistTransport` (HTTPS-only, strict host allowlist, redirect validation, proxy-aware) and caches sanitized results in `quota-cache.json`.
- **Aggregation & Pricing (`internal/application/`, `internal/domain/`, `internal/pricing/`)**: Merges parsed events into cumulative monthly shards, computes dynamic costs from the built-in pricing table, and writes the pre-aggregated `snapshot-cache.json` atomically so the UI opens instantaneously (stale-while-revalidate).

### 4. Optional Proxy Module (`proxy/Sources/DecadeGemini/`)

A standalone Swift package embedded by `Toki.app` and owned at the process level via `NativeProxy` so closing or rebuilding SwiftUI views never interrupts an active proxy session:

- Manages per-app forwarding rules via the local `ProxyBridge` CLI, local SOCKS5 handshake probing, environment/signature verification, optional app auto-toggle, and an in-memory event ring buffer.
- Isolated from usage collection and quota monitoring; completely inactive unless the user opens or enables Proxy mode.

## Local Storage & Data Format

All local state is stored under `~/Library/Application Support/Decade/` (overrideable via `DECADE_DATA_DIR`), with `0700` directory permissions and `0600` file permissions:

```text
~/Library/Application Support/Decade/
├── .toki-writer.lock               # Single-writer advisory lock
├── pre-native-v1/                  # One-time pre-migration backup
├── usage/
│   └── YYYY-MM.json                # Cumulative normalized monthly shards
├── collector/
│   ├── scan-cache.db               # Incremental file-parse cache (SQLite)
│   ├── cursor-cache/               # Cursor CSV parse cache
│   ├── antigravity-gm-cache.json   # Local AntiGravity cache
│   └── canonical-hostname          # Stable host identifier
├── cursor-credentials.json         # Optional local Cursor credentials
├── quota-cache.json                # Latest sanitized provider quota snapshots
├── snapshot-cache.json             # Atomic v2 pre-aggregated dashboard snapshot
├── settings.json                   # Legacy/shared collector settings
└── logs/                           # Optional diagnostics logs
```

### Storage Guarantees

- **Atomic Writes**: Monthly shards, quota caches, and snapshots are written to a sibling temporary file, `fsync`'d, and atomically renamed into place.
- **Cumulative Merge**: Each `usage/YYYY-MM.json` event carries a deterministic `event_id`—buckets keyed by `(hostname, source, model, project, bucket_start)` and sessions by `(hostname, source, session_hash)`. Repeated scans merge per-column maximums while preserving older events whose source logs have rotated out.
- **Destructive Rebuild**: Running `make rebuild` (`TokiCollector rebuild`) discards historical shards and regenerates them strictly from logs currently present on disk.
- **No Raw Content**: Prompts, responses, tool arguments, and provider credentials are never stored in usage shards, `quota-cache.json`, or `snapshot-cache.json`. UI preferences live in `UserDefaults`.
