# Per-app proxy guide

Toki can route selected macOS apps through a SOCKS5 or HTTP proxy. You choose which apps, destination IPs and TCP ports to forward. [ProxyBridge](https://github.com/InterceptSuite/ProxyBridge) applies the rules through its macOS network extension. You supply the proxy server. Usage tracking and quota checks work without this module.

## Set up your first app

Click the Toki menu bar icon and open **Proxy** (`⌘4`). You can also right-click the icon and choose **Proxy Management…**.

1. **Check the engine.** Open **Proxy → Settings**. If needed, install [ProxyBridge for macOS](https://github.com/InterceptSuite/ProxyBridge/releases), approve its network extension in System Settings and click **Check again**. Look for **Verified** next to the CLI. Quit any other ProxyBridge controller before starting forwarding.
2. **Add a server.** In **Endpoints → Add endpoint**, enter a name, protocol, host and port. Leave **Authentication** off unless the server requires credentials. Click **Test connection**, then **Save**. The first endpoint becomes the default for new apps.
3. **Choose an app.** In **Apps → Add app**, select an installed app. Choose its **Endpoint**, enable the app and keep one enabled rule with **Target IPs** `*`, **TCP ports** `443` and **Route via** set to **App default**. Save the app.
4. **Start forwarding.** Turn on the main switch in **Apps**. Wait for **Proxy running**. The app switch includes an app in the session. The main switch starts or stops the session for all enabled apps.
5. **Verify the route.** Make the app open a new connection to a matching destination. Check its count and latest connection time in **Activity**, then confirm the app received a response. An already open connection may keep its previous route.

**Which port goes where?** For a local SOCKS5 server at `127.0.0.1:1080`, enter `127.0.0.1` as **Host** and `1080` as **Port** in the endpoint editor. Keep `443` in **TCP ports** to match HTTPS connections to remote servers over TCP.

<p align="center">
  <img src="assets/proxy-apps-dark.png" width="280" alt="Apps tab showing four sample apps, their endpoint assignments and the main switch" />
  <img src="assets/proxy-activity-dark.png" width="280" alt="Activity tab showing the last session, per-app counts and event filters" />
</p>

The screenshots use sample data. **Sample** and read-only previews use a separate configuration with forwarding and endpoint tests disabled.

## Choose an endpoint

Several apps can share one endpoint. To reuse a fixed macOS proxy, choose **Endpoints → Import macOS proxy**, review the server and save it. Toki copies the settings once. Later system changes do not update the saved endpoint. PAC scripts are excluded.

### Import from Clash / Mihomo

If you run a mihomo-based macOS client (such as **Clash Verge Rev**, **Clash Party / Mihomo Party**, **Clash Nyanpasu**, or **ClashX Meta**), choose **Endpoints → Import from Clash** to bind different apps to different proxy groups or nodes without disturbing your client’s default port (such as `7890`).

- **Auto-detection & node selection.** Toki detects running clients, reads available proxy groups and nodes from the local External Controller API (loopback only), and assigns each selected node an isolated local `mixed` listener port starting from `17891`. Optional controller secrets are stored in macOS Keychain.
- **Dual-route config sync.** Toki automatically updates the client’s configuration using a marked block—preferring a **JS global override script** (with runtime filtering so renamed or removed subscription nodes never break reloads) and falling back to **YAML** for clients without JS overrides (such as ClashX Meta). Each sync writes both `listeners` (for direct TCP traffic intercepted by ProxyBridge) and prepended `PROCESS-NAME` rules (for apps like Chrome or Safari that route through macOS System Proxy). A `.toki.bak` backup is created before writing; if a file cannot be updated safely, Toki shows the generated snippet to paste manually.
- **Unified activity tracking.** While a session is running with enabled Clash-bound apps, Toki polls the local controller’s `/connections` endpoint (every 2 s when the panel is open, every 10 s when hidden) to display matching `PROCESS-NAME` connections alongside ProxyBridge counts, automatically skipping `toki-` listeners to avoid double-counting.

In **Settings → Defaults**, choose the initial endpoint and TCP ports for new apps. **Probe interval** sets how often Toki checks active endpoints. **Timeout** limits how long a test can wait for a response.

### Authentication

Enable **Authentication** only if the proxy server requires a username and password. These credentials belong to the server, separate from your login to the app.

- With authentication off, Toki omits credentials from both the connection test and the profile it sends to ProxyBridge.
- With authentication on, Toki uses SOCKS5 username/password negotiation or HTTP Basic proxy authentication. The username and a credential reference go in the configuration file. The password goes in macOS Keychain.
- When editing an existing authenticated endpoint, leave the password blank to keep it. Enter it again if you change the protocol, host, port or username.

Use only trusted servers and networks. These authentication methods do not encrypt the credentials in transit. See the [network policy](NETWORK_POLICY.md#optional-per-app-proxy-management) for details.

### What App default means

An enabled rule with **Route via → App default** uses the **Endpoint** selected at the top of that app’s settings in Toki. The TCP rule still applies. Toki reads this value from its own configuration. The target app’s internal proxy preferences are separate.

| Setting | Effect |
| --- | --- |
| **Settings → Defaults → Endpoint** | Preselects an endpoint when you add an app. Existing apps keep their assignments. |
| **Apps → App settings → Endpoint** | Sets the endpoint for this app’s rules that use **App default**. |
| **TCP forwarding → Route via** | Inherits the app endpoint or pins this rule to a named endpoint. |

With one saved server, **App default** and the named server initially produce the same route. The difference appears when you change the app’s endpoint. Suppose an app starts on **Local** and you switch it to **Office**.

| Target IPs | TCP ports | Route via | Before | After |
| --- | --- | --- | --- | --- |
| `*` | `443` | App default | Local | Office |
| `*` | `80,8080` | Local | Local | Local |

Before deleting an endpoint, reassign every app and rule referencing it, including disabled ones.

## Select apps and helper processes

**Settings → Available apps** lists installed bundles with a usable identifier and executable. Toki scans the top level of `/Applications`, `/System/Applications` and `~/Applications`. A built-in list groups familiar names under **Suggested apps**. Other discovered apps remain selectable. Use **Apps → Add app → Choose an app in Finder…** for a bundle elsewhere. Verify each app’s routing in **Activity**.

Start with **Helper processes** empty. Some apps delegate networking to a separate executable. If the main app works but a particular feature does not, click anywhere on the **Helper processes** row and select the relevant executable. The number beside the label counts selected helpers.

Toki discovers candidates inside the selected app’s `Contents/Frameworks`, `Contents/Helpers`, `Contents/XPCServices` and `Contents/Library/LoginItems` directories. The list can include launchers and crash handlers. A listed executable may be idle or have no networking role. Selected helpers match by exact executable path and share the app’s TCP rules. Review selections after an app update if a helper is missing.

## Define TCP rules

Each enabled rule matches both its **Target IPs** and **TCP ports**. Use **Add rule** to send different traffic to different endpoints.

| Field | Accepted values | Example |
| --- | --- | --- |
| **Target IPs** | Literal IPv4 or IPv6 addresses separated by commas, or `*` for all eligible addresses | `192.0.2.8,2001:db8::8` |
| **TCP ports** | Ports from 1 to 65535, inclusive ranges, comma-separated lists or `*` | `443,8000-8080` |

Use IP addresses instead of domain names or CIDR blocks. Two enabled rules for the same app cannot overlap on both IP and port. For example, `* / 443` already covers `192.0.2.8 / 443`. Disable or narrow the first rule before adding the second.

Toki excludes loopback destinations, UDP and DNS proxying. Apps may also connect to a local system proxy on their own. Those loopback connections will not appear in Toki’s forwarded count.

## Manage a session

- **Manual start.** Start or stop from **Apps** or the menu bar icon’s context menu. Click the menu bar icon again to hide the panel. Hiding the panel or switching to another tab keeps forwarding active, and running apps are also summarized at the bottom of **Overview**. Quitting Toki stops its CLI.
- **Automatic start.** With Toki running, enable **Start proxy when app opens** for an app. Opening it starts a session with **all enabled rules**. **Stop after last followed app exits** controls automatic shutdown. Manually started sessions stay on when apps exit.
- **Changes.** Editing active routes briefly interrupts forwarding while Toki stops the CLI, waits for rule cleanup and applies the new configuration. Connections can go directly during that gap or while forwarding is off. Check the status after saving.

## Verify and troubleshoot

**Endpoints** measures the SOCKS5 handshake or an HTTP response from the proxy itself. **Activity** counts matching connections reported by ProxyBridge. Only the app can confirm that its request succeeded.

| Symptom | What to check |
| --- | --- |
| Main switch unavailable | Add an endpoint, enable an app and enable at least one rule. Check whether the panel says **Sample**. |
| ProxyBridge cannot start | Check the CLI signature, extension approval and other running controllers in **Settings**. Check that every enabled app and selected helper still exists. |
| Endpoint unavailable | Check the host, port, protocol and credentials. Click the result to retest or use **Test all**. Startup checks every endpoint used by enabled rules. Periodic checks cover active endpoints only. |
| App works but its count stays at zero | Open a fresh connection. Check the port, IP, helper selection and whether the app is using UDP or connecting directly to a local proxy. |
| Count rises but the app fails | Check whether the proxy can reach the destination. Filter **Activity** by app or event type. **Copy diagnostics** provides a redacted summary. |

**Total TCP connections** counts matching TCP connections since the session started. A single connection can carry many requests and still counts once after it closes. The time beside each app is its latest connection. If a connection could belong to multiple apps, only the session total increases.

Each connection adds an event numbered within its app, or within the session if the app is unknown. The arrow points to the destination reported by ProxyBridge. With DNS proxying off this is usually an IP address. Toki displays a hostname when available and does no reverse lookup. The second line shows the transport, proxy type, matched endpoint name when known and any distinct process label. Hover for full details or right-click a connection and choose **Copy destination** to copy the host and port.

Toki keeps the latest 80 events across all apps and event types in memory. Filters apply to those 80 events. **Copy diagnostics** excludes destinations and names. **Clear** empties the list and leaves the counters intact. Starting a new session resets the counters.

## Saved settings and upgrades

Toki saves app assignments, rules and endpoint settings in `~/Library/Application Support/Decade/proxy.json` or under `DECADE_DATA_DIR` when set. A fresh installation starts empty. If no configuration file exists and an older version saved a Gemini follow preference, Toki imports the previous SOCKS5 endpoint at `127.0.0.1:7890` and TCP 443 rule once. It preserves both enabled and explicitly disabled follow preferences.

For implementation details, see the [architecture overview](ARCHITECTURE.md#proxybridge-compatibility). For a reproducible local routing test, see the [ProxyBridge integration test](../Packages/TokiProxy/IntegrationTests/README.md).
