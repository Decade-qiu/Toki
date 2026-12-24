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
        Proxy["TokiProxy\n(Optional Proxy Module)"]
    end

    subgraph Collector["TokiCollector (Bundled Go Binary)"]
        CLI["cmd/toki-collector\n(refresh | scan | rebuild | snapshot | report)"]
        Agents["internal/agents\n(15+ Local Log Parsers)"]
        Providers["internal/providers\n(Quota Clients + AllowlistTransport)"]
        Pricing["internal/pricing\n(Dynamic Cost Catalog)"]
    end

    subgraph Disk["~/Library/Application Support/Decade/ (0700)"]
        Usage["usage/YYYY-MM.json\n(Cumulative Monthly Shards)"]
        Cache["collector/scan-cache.db\n(Incremental Parse Cache)"]
        Snap["snapshot-cache.json\n(Atomic v2 UI Snapshot)"]
        Routes["proxy.json\n(Per-App TCP Rules)"]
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
    Proxy <--> Routes
    Proxy -- "credential references" --> Keychain["macOS Keychain"]
    Proxy -- "stdin rules" --> PB["ProxyBridge CLI\n(Optional Per-App TCP)"]
```

## Module Breakdown

### 1. Native macOS App (`App/`)

The macOS target (`Toki.xcodeproj`) is an `.accessory` app that lives in the menu bar and hosts all UI natively:

- **Lifecycle (`App/Lifecycle/`)**:
  - `TokiApp.swift`: Single-instance enforcement, system wake and midnight/timezone rollover observers, and clean shutdown of collector/proxy child processes.
  - `AppModel.swift`: Central `@MainActor` `ObservableObject` owning dashboard state, active period/page navigation (`overview`, `activity`, `insights`, `proxy`, `settings`), 8 visual themes, 11 languages, UserDefaults preferences (`native.preferences.v1`), and sample/read-only modes.
- **macOS Integration (`App/Mac/`)**:
  - `StatusItemController.swift` renders the menu bar icon, configurable metrics and context menu. The toucan uses the highest alert level among visible, available quotas. Only the image changes color, so the system retains control of the text color. The status button toggles the panel on mouse-up. The outside-click monitor ignores presses on the status item so a second click closes the panel exactly once.
  - `PanelController.swift`: Manages a borderless, non-activating `NSPanel` supporting both anchored popover and persistent desktop floating modes. The pin button and window preference share the same setting. Pinned panels float above normal windows across Spaces and ignore outside clicks. Prewarms layout off-screen and listens to macOS `DispatchSourceMemoryPressure` to evict the hosting view when hidden under memory pressure.
  - `HotKeyController.swift`, `PeriodPicker.swift`, `PageExport.swift`: Global keyboard shortcut registration, period selector, and full-height PNG export (`⇧⌘C`) including expanded sections.
- **Views (`App/Features/`, `App/Design/`)**:
  - `DashboardView` hosts the single-column `372 × 580` panel (with hidden vertical scroll indicators) with a toolbar above four underline tabs. Unselected tabs show icons only; the selected tab displays its icon, name, and bottom accent underline. The date menu shares the navigation row on usage pages. Overview shows totals, live provider quotas, the full multi-metric Trend chart (when enabled), and a compact list of currently proxied apps. Activity combines the daily activity heatmap and coding rhythm. Insights shows each available section (`AGENTS` across Tokens/Cost/Sessions/Prompts, `MODELS`, `CACHE BY MODEL`, `SKILLS`, and `MCP CALLS`) with list/pie selectors and per-row details. Settings opens separately, with dedicated pages for menu bar options, providers, charts and window behavior.

### 2. Shared Swift Package (`Packages/TokiKit/`)

- **`TokiCore`**: Pure value types and view-model logic (`Dashboard`, `Snapshot`, `Preferences`, `Insights`, `Timeline`, and built-in synthetic `Sample` fixtures).
  - `QuotaThresholds` stores limits as percentages used (defaults of 50% for warning and 80% for critical). Remaining mode displays and edits their complements (50% and 20%). Both limits are inclusive.
- **`TokiData`**:
  - `SnapshotFileSource`: Reads and validates schema v2 `snapshot-cache.json` and `settings.json`.
  - `Collector` & `RefreshCoordinator`: Launches `Contents/Helpers/TokiCollector refresh` on demand in a single-flight background task, communicates strictly via exit codes (`0` success, `1` failed, `2` partial, `3` busy, `4` incompatible, `5` backupFailed, `6` timeout), and terminates cleanly on app exit.

### 3. On-Demand Go Collector (`cmd/toki-collector/`, `internal/`)

Compiled into a universal binary at `Toki.app/Contents/Helpers/TokiCollector` and invoked for refreshes and uncached date ranges.

- **Process Locking & Safety (`cmd/toki-collector/`, `internal/engine/`)** — Writers acquire an exclusive advisory file lock (`.toki-writer.lock`), validate schema compatibility and create a one-time `pre-native-v1/` backup before the first write.
- **Log Parsers (`internal/agents/`)**: Incremental parsers for 15+ local AI coding agents, backed by a SQLite scan cache (`collector/scan-cache.db`) to skip unchanged log files.
- **Quota Providers (`internal/providers/`, `internal/security/`)**: Fetches plan quotas via `AllowlistTransport` (HTTPS-only, strict host allowlist, redirect validation, proxy-aware) and caches sanitized results in `quota-cache.json`.
- **Aggregation & Pricing (`internal/application/`, `internal/domain/`, `internal/pricing/`)**: Merges parsed events into cumulative monthly shards, computes dynamic costs from the built-in pricing table, and writes the pre-aggregated `snapshot-cache.json` atomically so the UI opens instantaneously (stale-while-revalidate).

#### Usage reports and activity

The four original shortcuts and the menu bar read the v2 snapshot. TokiCore resolves inclusive custom dates in the local Gregorian calendar. It sends half-open instants and the comparison interval to `TokiCollector report` as one JSON argument. The helper reads monthly shards under a shared lock, without scanner or provider initialization, and returns a single report on stdout. Older shards can contain resumed sessions. The app cancels superseded requests and retains up to 12 recent reports per snapshot.

The date menu contains Today, 7 Days, 30 Days, All Time and Custom. Custom dates and rolling windows compare with the preceding equal number of civil days. Today's comparison ends at yesterday's corresponding local time. All Time has no comparison. Overview, Activity and Insights share a range. Quotas show current values. The calendar remembers its own span, initially 180 days. The 365-day view starts at the latest week. Hovering a cell outlines it and displays its date and token count in the inline summary row below the heatmap. Clicking, Space or Return expands the inline detail panel (cost, messages, sessions, top model, and **Daily insights**). Daily insights temporarily opens that day, and leaving it restores the previous range unless the user picked another range. Each usage page restores its vertical scroll position. Activity also restores the horizontal grid position. PNG exports omit navigation, hover and focus indicators.

#### Coding Rhythm

Activity reads the optional `activity_hours` array in each preset and custom report. Its 168 slots use Sunday-first local weekday order, followed by hour (00–23). The app rotates the rows to the configured first weekday. Older snapshots without the array show a refresh prompt. Existing usage buckets provide tokens and estimated API-equivalent cents. Rhythm skips session records and requires no additional log parsing, history migration or per-session data.

The menu selects totals or averages and optionally filters by agent and model. Unfiltered views reuse the snapshot. A filtered request uses the read-only report helper to return just the 168 slots for both metrics. Agent filters include wrappers. Model filters use the same canonical names as the model breakdown. Filtering preserves date coverage and does not affect other charts.

Partial weeks contribute only their included dates. On a fall-back day both occurrences of the same hour contribute usage and count as one date. A skipped hour contributes no date. Average mode divides each cell total by its covered dates, including zeroes. A date is covered when it has a usage bucket. A partial scan counts only dates with recorded activity in the slot. A filled zero means no recorded use, an outline indicates unavailable history and a dot indicates no occurrence within the range.

Peak identifies the largest single cell. The usage-patterns card below the heatmap is always visible: its top row shows the hovered or clicked weekday/hour slot with its token or cost value (defaulting to `Peak · …` when idle), followed by active dates over covered dates for that slot, weekday/weekend shares, top day/hour, and most regular slot. Clicking a cell pins that slot in the card until clicked again, while only hovered cells draw a border outline. Top day compares all seven days of the week, including weekends. Top hour compares 24 hours across all days. Totals rank row and column sums. Averages rank days by the sum of hourly means and hours by the mean across all covered dates. Weekday and weekend shares always use actual range totals. Regularity requires at least two active dates, ranking by active dates, then frequency and selected value. Pointer highlights clear on exit. Keyboard navigation uses the arrow keys. Exports preserve the selected metric, mode and filters without hover or focus.

### 4. Optional Proxy Module (`Packages/TokiProxy/Sources/TokiProxy/`)

The Swift package runs in Toki’s process independently of the Go collector. See the [Proxy guide](PROXY.md) for setup, routing examples and troubleshooting.

- **Session ownership.** `NativeProxy` connects the panel to a shared `Integration` and `Model`. Closing or rebuilding the panel leaves the session running. AppKit launch and exit notifications drive automatic sessions. On wake, Toki reconciles running apps and rechecks active endpoints. Quitting Toki stops its CLI and waits for exit. Sample and read-only views use a separate, inert model.
- **Configuration.** `ConfigurationStore` loads a versioned `proxy.json` and migrates an explicit legacy `GeminiProxy.follow` preference once. Fresh profiles start empty. `AppCatalog` finds installed bundles and `EmbeddedTools` discovers helper executables inside each bundle. `SystemProxy` imports fixed macOS settings on request.
- **Activation.** `EngineCheck` verifies the CLI signature and checks for competing controllers. `Profile` resolves each enabled rule to its explicit endpoint or the app’s endpoint. After `EndpointProbe` checks the referenced servers, `BridgeProcess` sends the profile to the CLI over stdin. Toki waits for confirmation that DNS proxying is off, the expected rules were applied and forwarding is ready.
- **Clash / Mihomo integration.** `ClashClientDetector` identifies local mihomo clients (Clash Verge Rev, Clash Party, Clash Nyanpasu, ClashX Meta) and selects JS global override sync when supported or YAML sync otherwise. `ClashClient` queries loopback External Controller endpoints (`/proxies`, `/delay`, `/connections`), `ClashConfigSync` incrementally manages marked `listeners` and `PROCESS-NAME` blocks with `.toki.bak` backups, and `ClashConnectionTracker` polls `/connections` (2 s visible / 10 s hidden) while filtering out `toki-` listeners to avoid double-counting ProxyBridge traffic.
- **Runtime changes.** CLI events are checked against the active profile. A scope violation stops forwarding. A failed periodic probe marks the session for attention without changing its routes. Changes to active routes require confirmed cleanup before restart. If activation fails, the saved settings remain available for correction.

#### ProxyBridge compatibility

The offline compatibility fixture [MultipleApps.pbprofile](../Packages/TokiProxy/Fixtures/MultipleApps.pbprofile) was checked with the [macOS 4.3.0 CLI profile loader](https://github.com/InterceptSuite/ProxyBridge/blob/v4.3.0_Macos/MacOS/ProxyBridge/ProxyBridge/CLIProfile.swift) and [extension matcher](https://github.com/InterceptSuite/ProxyBridge/blob/v4.3.0_Macos/MacOS/ProxyBridge/extension/AppProxyProvider.swift). It exercises two proxy types and three bundle IDs. The CLI expects semicolons between target IPs and accepts commas between ports. The editor accepts commas for both. DNS and hostname forwarding remain disabled. A successful parse does not imply that an installed extension is authorized.

Run `make native-test` for the configuration, loopback probe and simulated engine tests. Run `make smoke` to render the 372 × 580 point panel across all eight themes in both appearances, the four main tabs in English and Chinese and additional localized samples in `bin/native-preview`. Neither command needs a live ProxyBridge session. The [opt-in integration test](../Packages/TokiProxy/IntegrationTests/README.md) exercises the installed extension with signed test apps and local SOCKS5 and HTTP gateways. It verifies application and helper matching, bypass rules, reconfiguration and cleanup.

#### Checking an installed application

With Toki closed and a valid app rule saved, run the release binary from the repository root to start forwarding and print a short diagnostic summary.

```sh
./dist/Toki.app/Contents/MacOS/Toki --start --proxy-check
```

The [console output](NETWORK_POLICY.md#optional-per-app-proxy-management) stops after five connections, three minutes or the end of the first session, whichever comes first. Toki continues running until you quit it. The saved follow preferences stay unchanged. The ready line requires successful endpoint checks, DNS proxying off, the expected rule count and CLI readiness. The by-app counters follow enabled app order, excluding apps without enabled rules. Ambiguous matches increment the total only. Close and reopen the target app normally if it reuses existing sockets. Check the app for received data separately.

## Local Storage & Data Format

Toki stores its data files under `~/Library/Application Support/Decade/` by default. Set `DECADE_DATA_DIR` to override this location. Proxy passwords live in macOS Keychain and UI preferences live in `UserDefaults`.

```text
~/Library/Application Support/Decade/
├── .toki-writer.lock               # Single-writer advisory lock
├── pre-native-v1/                  # One-time pre-migration backup
├── usage/
│   └── YYYY-MM.json                # Cumulative normalized monthly shards
├── collector/
│   ├── scan-cache.db               # Incremental file-parse cache (SQLite)
│   ├── zed-usage.db                # Anchored first-observed Zed request timestamps
│   ├── antigravity-gm-cache.json   # Local AntiGravity cache
│   └── canonical-hostname          # Stable host identifier
├── cursor-credentials.json         # Optional local Cursor credentials
├── provider-credentials.json       # Optional user-supplied provider credentials (0600)
├── pricing-overrides.json          # Optional pricing catalog overrides
├── quota-cache.json                # Latest sanitized provider quota snapshots
├── snapshot-cache.json             # Atomic v2 pre-aggregated dashboard snapshot
├── proxy.json                      # Optional endpoints, Keychain references, apps and rules
├── settings.json                   # Legacy/shared collector settings
└── logs/collector.log              # Sanitized collector failure diagnostics (0600, rotated)
```

### Storage Guarantees

- **Atomic Writes**: Monthly shards, quota caches, and snapshots are written to a sibling temporary file, `fsync`'d, and atomically renamed into place.
- **Cumulative Merge**: Each `usage/YYYY-MM.json` event carries a deterministic `event_id`—buckets keyed by `(hostname, source, model, project, bucket_start)` and sessions by `(hostname, source, session_hash)`. Repeated scans merge per-column maximums while preserving older events whose source logs have rotated out.
- **Destructive Rebuild**: Running `make rebuild` (`TokiCollector rebuild`) regenerates the current host's shards strictly from logs currently present on disk while preserving events imported from other hostnames (`hostname`).
- **No Raw Content**: Prompts, responses, tool arguments, and provider credentials are never stored in usage shards, `quota-cache.json`, `snapshot-cache.json`, or `logs/collector.log`.
