<div align="center">

English | **[简体中文](README_cn.md)** | [日本語](README_ja.md) | [한국어](README_ko.md) | [Русский](README_ru.md) | [Español](README_es.md)

</div>

<div align="center">

# TestSecScan

**Distributed Vulnerability Scanning System**

Web & Host Vulnerability Scanning · AI Penetration Agent · Code Audit · SCA · MCP Automation

[Download Release](https://github.com/xsssql/TestSecScan/releases)
· [Quick Start](#quick-start)
· [Distributed Deployment](#distributed-deployment)
· [Automation](#automation)
· [Building from Source](#building-from-source)

</div>

> This tool may only be used in security testing scenarios with explicit written authorization. Please read the [Compliance Notice](#compliance-notice) at the end of this document before use.
> All scan targets shown in the screenshots are test environments.

## Table of Contents

- [Introduction](#introduction)
- [UI Preview](#ui-preview)
- [Architecture](#architecture)
- [Features](#features)
- [Quick Start](#quick-start)
- [Nodes and Components](#nodes-and-components)
- [Distributed Deployment](#distributed-deployment)
- [Automation](#automation)
- [POC Templates](#poc-templates)
- [Building from Source](#building-from-source)
- [Upgrades](#upgrades)
- [FAQ](#faq)
- [Compliance Notice](#compliance-notice)

## Introduction

TestSecScan is a distributed vulnerability scanning system composed of four parts: a **Controller, a Desktop GUI, Scan Nodes, and an AI Penetration Agent**.

It brings web asset discovery, POC-based vulnerability scanning, host port and service identification, fingerprinting, code audit, SCA component analysis, AI-driven penetration verification, and report export into a single task system: the GUI handles interaction and presentation, the controller handles scheduling and data, and scan nodes and the AI penetration agent do the actual work — all three can be deployed on different machines for horizontal scaling. The system also provides HTTP API and MCP (Model Context Protocol) interfaces, making it easy to plug into CI/CD pipelines or drive it with an LLM agent.

**Highlights**

- **Distributed architecture**: the controller orchestrates everything; scan nodes and AI penetration agents can be deployed on multiple machines. Components communicate over mTLS (TLS 1.3 + HTTP/2 mutual authentication) with certificates issued and renewed automatically.
- **Multi-form POCs**: YAML, Go (hot-loaded), and WASM (sandboxed) templates; a built-in POC library of over ten thousand entries; online editing, single-shot testing, and distribution through the POC store.
- **Web & host scanning in one system**: the web side covers active POC scanning, crawling, passive traffic proxy capture, fingerprinting and version matching; the host side covers port scanning, service identification, component vulnerabilities, and weak-credential probing.
- **AI penetration agent**: LLM-driven ReAct-style penetration verification that pushes from "found a vulnerability" to "confirmed exploitability", with task-level penetration reports.
- **Code audit & SCA**: rule matching + AST interprocedural taint analysis + dependency component vulnerability (SCA) comparison.
- **Automation-friendly**: HTTP API, CI/CD scan gates, MCP service (200+ tools).
- **Bilingual UI**: interface, logs, and CLI help in both Chinese and English.

## UI Preview

| | |
|---|---|
| <img src="docs/images/overview.png" alt="System overview"> | <img src="docs/images/task-template.png" alt="New web task: scan template"> |
| System overview | New web task: choosing a scan template |
| <img src="docs/images/scan-result.png" alt="Scan results"> | <img src="docs/images/vuln-detail.png" alt="Vulnerability detail"> |
| Scan results (real-time match result tree + task detail) | Vulnerability detail (request / response messages) |
| <img src="docs/images/host-scan.png" alt="Host scan"> | <img src="docs/images/ai-agent.png" alt="AI penetration agent"> |
| Host scan: built-in scan templates | AI penetration agent: session progress and task history |

<details>
<summary>More screenshots (click to expand)</summary>

| | |
|---|---|
| <img src="docs/images/task-list.png" alt="Task list"> | <img src="docs/images/task-advanced.png" alt="Advanced settings"> |
| Task list | New web task: advanced settings |
| <img src="docs/images/passive-proxy.png" alt="Passive traffic proxy settings"> | <img src="docs/images/poc-list.png" alt="POC template list"> |
| Passive traffic proxy, port listening, and allow/deny lists | POC template list |
| <img src="docs/images/host-vuln-template.png" alt="Host vulnerability template editor"> | <img src="docs/images/poc-store.png" alt="POC store"> |
| Host vulnerability template editor | POC store |
| <img src="docs/images/fingerprint.png" alt="Fingerprinting"> | <img src="docs/images/ca-rules.png" alt="Code audit rules"> |
| Fingerprinting | Code audit rules |
| <img src="docs/images/sca-lib.png" alt="SCA component library"> | <img src="docs/images/cve-lib.png" alt="CVE vulnerability library"> |
| SCA component library | CVE vulnerability library |
| <img src="docs/images/ai-prompts.png" alt="Prompt group configuration"> | <img src="docs/images/mcp.png" alt="MCP interface"> |
| AI penetration agent: prompt group configuration | MCP interface |
| <img src="docs/images/brute.png" alt="Brute force"> | <img src="docs/images/stress-report.png" alt="Stress test report"> |
| Brute force: packets and variables | Stress test report |
| <img src="docs/images/plugin-store.png" alt="Plugin store"> | <img src="docs/images/plugin-config.png" alt="Built-in plugin configuration"> |
| Plugin store | Built-in plugin configuration |
| <img src="docs/images/path-scan.png" alt="Directory scan dictionaries"> | <img src="docs/images/encoding.png" alt="Encoding / decoding"> |
| Directory scan dictionaries | Encoding / decoding |

</details>

## Architecture

```
Desktop GUI    TestSecScanGui          Task orchestration, result presentation, system settings; connects only to the controller, never scans
      │  mTLS (TLS 1.3 + HTTP/2 mutual authentication), default port 8812
      ▼
Controller     TestSecController       Task queue & scheduling, vulnerability database & results, certificate issuance, HTTP API, MCP service
      │
      ├─ mTLS ──▶  Scan nodes (TestSecScanClient, deployable on multiple machines)
      │            Execute POC / crawler / passive proxy / host scans
      │
      ├─ mTLS ──▶  AI penetration agents (TestSecScanAiAgent, deployable on multiple machines)
      │            LLM-driven vulnerability verification, code audit, SCA
      │
      └─ HTTPS ─▶  Official cloud service (TestSecVulnService, optional)
                   POC / plugin stores, vulnerability database sync, OOB platform, online upgrades
```

| Component | Project Directory | Executable | Responsibility |
|---|---|---|---|
| Desktop GUI | `TestSecScanGui` | `TestSecScan` | Electron + Vue 3 desktop app for interaction and presentation; in standalone mode it launches the local controller, scan node, and AI agent |
| Controller | `TestSecController` | `TestSecController` | System hub: registration & certificates, task queue & scheduling, vulnerability & result storage, POC library, HTTP API, MCP service |
| Scan node | `TestSecScanClient` | `TestSecScanClient` | Performs the actual work: web / host scanning, crawling, passive proxy, brute force, stress testing |
| AI penetration agent | `TestSecScanAiAgent` | `TestSecScanAiAgent` | Runs AI penetration sessions, code audit, and SCA analysis |
| Updater | `TestSecScanUpdater` | `TestSecScanUpdater` | Executes program replacement for portable and online upgrades |

Communication and security mechanisms:

- The controller is also a built-in CA. On first registration, nodes, the GUI, and AI agents automatically generate keys and request certificates — **no need to copy certificates from the controller**; after registration, each component communicates with its own certificate.
- Certificate lifetimes: node certificates 30 days, CA 10 years, server certificates 5 years; automatic renewal when less than 7 days remain.
- Enrollment passphrases start with `tss1_`; the controller stores only their hash. Supports enrollment windows (default 2 hours, up to 24 hours) and long-term registration tokens (default 90 days, can be restricted to the `gui` / `scan` / `ai` roles).
- Supports a passphrase-free enrollment window (fixed 10 minutes) and source IP allowlists (`ctl.AllowSourceIPs`).

## Features

### Web Scanning

- **Target collection**: manually add URLs (HTTP / WebSocket / SSE), or capture browser traffic through the passive traffic proxy; intercepted requests can be intercepted and modified on the "Intercepted Packets" tab.
- **POC scanning**: run by scan template or curated POC list, with support for excluding specific POCs; optional version matching against the local CVE library.
- **Crawler & incremental**: automated crawler (depth 1–10), incremental scanning, scheduled tasks.
- **Asset identification**: website fingerprint filtering and active fingerprint probing, version matching, real-time sensitive-information detection.
- **Scope control**: domain allow/deny lists, match-and-replace rules, cookies and custom headers, Hosts, restricted scan scope, skip-scan configuration.
- **Scheduling**: multi-node distributed scanning, scan priority, concurrency / timeout / retry control.

### Host Scanning

- Targets support IP, domain, CIDR ranges, and URLs; targets and ports can be excluded.
- TCP / SYN port scanning, ping and ARP liveness probing, banner grabbing and service identification.
- Built-in host scan templates: TOP100 quick scan, common-port standard scan, full-port deep scan, web service fingerprint scan, intranet weak-credential specialist, no-ping direct scan, TOP1000 standard scan, and more.
- Host component template probing with CVE version-range matching; optional weak-credential attempts (Redis, FTP, MongoDB, Memcached, HTTP Basic) and UDP component probing (DNS, SNMP, NTP).

### Fingerprinting

A dedicated fingerprinting task that always probes the home page, `favicon.ico`, and `robots.txt`, with optional deep probing. The rule library is organized across the seven dimensions `lang` / `app` / `server` / `os` / `waf` / `cdn` / `device`, ships with about 12,000 rules, and supports custom rules with enable/disable switches.

### POC Templates

- Template list, POC store, scan template management.
- Built-in web template editor, host template editor, Go and WASM template projects, plus single-shot "test & verify".
- Supports metadata such as severity, CVE ID, CWE, CVSS, affected components, and multilingual text; templates can be signed and distributed through the store.

### Code Audit & SCA

- Upload a source package (`.zip` / `.rar` / `.7z` / `.tar.gz` / `.gz`); the AI penetration agent performs the audit.
- Rule matching (regex / multi-keyword + path filtering) + AST interprocedural taint analysis, supporting PHP, Python, Java, JavaScript / TypeScript, Go, C / C++, C#, Ruby, and more.
- SCA: parses dependency manifests inside the audit package and compares them against the offline SCA vulnerability library.
- Audit findings can be graded and statused, added to suppression lists, turned into AI fix suggestions, or batch-built into POCs.

### AI Penetration Agent

- **Node management**: view CPU / memory load of online AI agents; run automatically or on a chosen node.
- **Sessions**: right-click "AI Analysis" on a vulnerability in scan results to start a verification session; supports free conversation and configuration self-checks; session progress and task reports are viewable, and follow-up questions continue after completion.
- **Configurable**: prompt groups, skill library, built-in tools, external tool invocation, engineering flow diagrams.
- **Safety constraints**: safe mode, dangerous-action confirmation, external tool signing.
- **Model access**: compatible with OpenAI Chat Completions, OpenAI Responses, and Anthropic Messages protocols, with custom BaseURL support.

### Other Tools

- **OOB platform**: DNSLog, ICMP, TCP, and UDP callback records, with temporary domains and port listening.
- **Packet replay & brute force**: Intruder-style HTTP brute force with cluster bomb and pitchfork modes and hit-keyword detection.
- **Stress testing**: fixed concurrency, fixed rate, and fixed total load models, with KPI, error distribution, and per-request details.
- **Directory scanning**: directory dictionary template management and scanning.
- **Global hooks**: traffic capture rules by keyword, with matched traffic viewable.
- **Dynamic plugins**: plugin store, per-plugin-directory sandbox permissions, controller-local signing.
- **Report export**: HTML / Markdown / Word / PDF.

## Quick Start

### Download and Install

Go to [Releases](https://github.com/xsssql/TestSecScan/releases) and download the package for your platform:

| Platform | Package | Notes |
|---|---|---|
| Windows x64 / x86 | `TestSecScan-<version>-x64-setup.exe`, `-ia32-setup.exe` | NSIS wizard installer with optional install directory |
| Windows | `TestSecScan-<version>-windows-amd64-portable.zip` | Portable, unzip and run |
| Linux amd64 / arm64 | `TestSecScan-<version>-linux-<arch>-portable.zip` | Portable; run the launcher `testsecscan.sh` after unzipping |
| macOS amd64 / arm64 | `TestSecScan-<version>-darwin-<arch>-portable.zip` | Portable (unsigned package) |

File names are subject to what is actually published on the Releases page. The release package already contains the controller, scan node, AI penetration agent, and updater — no separate downloads needed. Installation root layout:

```
<install root>/
├─ TestSecScan                 # Desktop GUI
├─ Controller/                 # Controller (CtlConfig/ config & data, log/ logs)
├─ ScanNode/                   # Scan node (ScanConfig/ config)
├─ AiAgent/                    # AI agent (AiConfig/ config)
└─ TestSecScanUpdater          # Updater
```

Runtime: Windows 10 or later, or mainstream Linux / macOS distributions; the desktop app is based on Electron 42.

### Standalone Mode (Default)

1. Launch the GUI, read and accept the User Agreement and Privacy Policy.
2. Standalone mode is the default: the GUI automatically launches the local controller, scan node, and AI agent — no manual configuration.
3. On first launch the UI shows a "Quick Start" guide; you can reopen it anytime from the "About" menu.

### Running Your First Web Scan

The built-in recommended flow (passive traffic capture):

1. **Start passive traffic listening**: open "New Web Task", go to "Task Settings > Passive Traffic Port Listening", and click "Start".
2. **Install the root certificate**: click "Auto-install Root Certificate" to install the MITM root certificate on the machine running the scan node. This is required for proxying HTTPS traffic.
3. **Point your browser at the proxy**: set the browser proxy to the listening address, default port `8890`.
4. **Check the scan URLs**: switch to the "Scan URLs" tab and check the URLs to scan (you can also add URLs manually here).
5. **Save & start**: pick a scan template under "Task Settings 2", enter a task name in "Advanced Settings", and click "Save & Start".
6. **View results**: open the "Task List", right-click the target task, and choose "View Scan Results".

If you only need to scan known URLs, skip steps 1–3: add the URLs on the "Scan URLs" tab and save & start.

### Running a Host Scan

Open "Host & Web Scan > Host Scan", enter targets (IP / CIDR / domain / URL, mixed and multi-line paste supported), pick built-in host scan templates and scan settings as needed, then click "Save & Start" or "Add Scheduled Task".

### Using the AI Penetration Agent

1. In "AI Penetration Agent > Settings", configure your model provider (OpenAI / Anthropic compatible, custom BaseURL supported).
2. Confirm an online node is shown at the top of the panel.
3. Right-click a vulnerability in "Scan Results" and choose "AI Analysis" to start a verification session; view session progress and reports in the "AI Penetration Agent" panel.

## Nodes and Components

### Controller `TestSecController`

The controller is the system hub. It does not depend on the GUI and can run standalone from the command line (ideal for servers or containers).

```bash
TestSecController            # start without arguments
TestSecController --help     # show help
```

Starting without arguments runs the controller; other admin commands are listed below (flags accept `--flag value` or `--flag=value`).

Common admin commands:

| Command | Effect |
|---|---|
| `TestSecController -reg` | Start the controller and open a 10-minute passphrase-free enrollment window (opened only at startup; exits if the controller is already running) |
| `TestSecController enroll open [--hours 2] [--countdown 10] [--max-uses 0] [--no-start]` | Open an enrollment window and generate an enrollment passphrase; `--hours` up to 24, `--countdown 0` skips the wait, `--max-uses` limits how many nodes may enroll, `--no-start` only prints the passphrase |
| `TestSecController enroll close` | Close the enrollment window and revoke the window passphrase (already-enrolled nodes are unaffected) |
| `TestSecController token new [--role gui\|scan\|ai] [--days 90] [--countdown 10] [--max-uses 0] [--no-start]` | Generate a long-term registration token; empty `--role` means any role |
| `TestSecController token list` | List tokens (no plaintext) |
| `TestSecController token revoke <ID>` | Revoke a token (already-enrolled nodes are unaffected) |
| `TestSecController node list` | Show the node ledger |
| `TestSecController node revoke <UUID>` | Revoke a node certificate; the node can no longer renew / reconnect |
| `TestSecController ca info` | Show CA certificate fingerprints and the PKI directory |

Notes:

- The enrollment passphrase printed by `enroll open` is **shown only once** — copy it immediately. By default the controller starts after a 10-second countdown; if the controller is already running the change takes effect hot, with no restart.
- The CLI language can be forced with the environment variable `TSS_CLI_LANG=cn|en`; by default it follows the config or system language.

Key configuration (`Controller/CtlConfig/CtlConfig.yaml`, auto-generated on first start, every option documented in Chinese; on startup only missing entries are filled in, existing values are never overwritten):

| Key | Default | Description |
|---|---|---|
| `ctl.TcpSec.ListenPort` | `0.0.0.0:8812` | Node / GUI / AI agent access port (mTLS); automatically bumps upward if occupied |
| `ctl.api.enabled` | `false` | Whether the HTTP API service is enabled |
| `ctl.api.listen` | `:8443` | HTTP API / MCP listen address |
| `ctl.api.httpEnabled` | `false` | Whether the same port also accepts plaintext HTTP |
| `ctl.api.mcp.enabled` | `false` | Whether MCP is enabled (endpoint defaults to `/mcp`) |
| `ctl.AllowSourceIPs` | empty | Global source IP allowlist (single IPs or CIDRs), shared by node access, passive traffic, and API; empty means allow all |
| `ctl.ScanningRange` | empty | Default restricted scan scope, prevents out-of-scope scanning |
| `ctl.DBConf.DatabaseType` | `sqlite` | Database type: `sqlite` (default) / `mysql` (5.6.5+) / `postgres` (9.6+) |
| `ctl.intranetDeploy` | `false` | `true` for intranet deployment: no connection to the official cloud service, no cloud content pulled |
| `Language` | follows system | UI and log language: `cn` / `en` |

Other related files: prompt groups / skill library / provider groups live in `CtlConfig/ai/*.json`; per-node configuration lives in `CtlConfig/nodes/<node UUID>.yaml`; the built-in CA and certificates live in `certs/tcpsec`.

### Scan Node `TestSecScanClient`

```bash
# Start after writing the controller address and enrollment passphrase
TestSecScanClient -controller <controller IP>:8812 -token <enrollment passphrase>
```

You can also write the values into `ScanConfig/ScanConfig.yaml` and start directly: `scan.ControllerAddr` (controller address, falls back to `127.0.0.1:8812`), `scan.TcpSec.EnrollToken` (enrollment passphrase), `scan.TcpSec.CertDir` (certificate directory, default `certs/scannode`). Arguments other than `-controller` and `-token` are ignored.

The scan node performs the actual work: POC scanning, crawling, passive proxy and traffic interception, host port and component probing, fingerprint probing, brute force, and stress testing.

### AI Penetration Agent `TestSecScanAiAgent`

```bash
TestSecScanAiAgent -controller <controller IP>:8812 -token <enrollment passphrase>
```

Configuration file: `AiConfig/AiAgent.yaml` with `ai.ControllerAddr`, `ai.TcpSec.EnrollToken`, `ai.TcpSec.CertDir` (default `certs/aiagent`). The AI agent is pure Go (`CGO_ENABLED=0`) and cross-compilable; it embeds no models — models are provided by the configured provider.

### Desktop GUI

The GUI has two run modes, controlled by `config.SingleModeConfig.RunMode` in `GuiConfig/config.yaml`; changes take effect on next start:

| Mode | Value | Behavior |
|---|---|---|
| Standalone (default) | `single` | On start, launches the local controller, scan node, and AI agent |
| Distributed | `distributed` | Connects only to a remote controller; does not launch local components |

Common launch flags: `--help` shows help; `--debug` (equivalents `-d`, `--no-components`, `--skip-components`, `--skip-nodes`, `--tss-debug`) starts in debug mode without launching the local controller / scan node / AI agent, useful for UI-only work. Global shortcut `Ctrl+Shift+I` toggles DevTools.

## Distributed Deployment

### When to Use

- Scan nodes spread across network segments, to reach targets from nearby.
- More nodes for higher concurrency, or AI agents deployed on machines with access to LLM APIs.
- Running the controller headless on a server, with multiple people connecting via the GUI.

### Port List

| Port | Direction | Purpose |
|---|---|---|
| 8812/TCP | nodes, GUI, AI agents → controller | Controller access (mTLS), maps to `ctl.TcpSec.ListenPort` |
| 8443/TCP | API / MCP clients → controller | HTTP API and MCP (disabled by default; listens when enabled) |
| 8890/TCP | browser → scan node | Passive traffic proxy listening (per task, editable in the UI) |
| 443/TCP | controller → official cloud service | Store, library sync, online upgrades (optional; skipped in intranet deploy mode) |

### Deployment Steps

**Step 1: generate an enrollment passphrase on the controller machine**

```bash
# Option A: open an enrollment window and generate a passphrase (default 2 hours), then start the controller
TestSecController enroll open

# Option B: start the controller and open a 10-minute passphrase-free window
# (during the window, nodes only need the controller IP + port to enroll)
TestSecController -reg
```

The terminal prints the enrollment passphrase (starting with `tss1_`) and the node enrollment command. **The passphrase is shown only once** — copy it immediately. One passphrase can enroll multiple nodes while valid.

**Step 2: enroll and start on the node machines**

```bash
# Scan node
TestSecScanClient -controller <controller IP>:8812 -token <enrollment passphrase>

# AI penetration agent
TestSecScanAiAgent -controller <controller IP>:8812 -token <enrollment passphrase>
```

On first enrollment, nodes automatically generate keys and request certificates — no need to copy certificates from the controller; after enrollment, nodes use their own certificates and no longer depend on the passphrase.

**Step 3: connect the GUI (optional)**

In the GUI, open "Settings > Run Configuration > Run Mode Configuration > Distributed Mode", fill in the controller IP, port, and enrollment passphrase, and click "Enroll to Controller". No command line needed for the GUI.

**Step 4: verify**

```bash
TestSecController node list      # show the node ledger
TestSecController ca info        # show CA certificate fingerprints
```

### Day-to-day Management

- **Long-term tokens**: for frequent node enrollment, generate a long-term token with `token new` (default 90 days) and manage it with `token list` / `token revoke <ID>`. Long-term tokens also work for the GUI's "Enroll to Controller".
- **Removing nodes**: `node revoke <UUID>` revokes the node certificate; the node can no longer renew or reconnect.
- **Restricting sources**: put allowed IPs or CIDRs into `ctl.AllowSourceIPs`; empty means unrestricted.
- **Changing ports**: edit `ctl.TcpSec.ListenPort` and restart the controller; update `-controller` on nodes accordingly.

### Headless Deployment (Servers / CI)

The controller does not depend on the GUI and can be deployed alone:

1. Prepare the controller binary and run `TestSecController` directly.
2. Enable the API in `CtlConfig/CtlConfig.yaml`: `ctl.api.enabled: true`, set `ctl.api.listen` as needed; enable `ctl.api.mcp.enabled` for MCP.
3. API accounts: the first admin account is `admin` with a randomly generated initial password, printed once as a red ERROR log on the controller's **first start** (search for "initial admin account created"). You can also pre-provision API keys in `ctl.api.auth.apiKeys` (imported only on first start).
4. Enroll nodes as above; then create tasks and read results via the HTTP API or MCP.

## Automation

### HTTP API

The API service is disabled by default. Enable it with `ctl.api.enabled: true`, or in the GUI under "Settings > API Settings". The listen address defaults to `:8443` (HTTPS, self-signed certificate).

| Auth method | Usage | Typical scenario |
|---|---|---|
| JWT | `Authorization: Bearer <token>`, obtained via `POST /api/v1/auth/login` | Human interaction, short-lived scripts |
| API Key | `X-Api-Key: tss-xxxxx`, created in GUI "Settings > API Settings > API Key"; plaintext shown only at creation | Service-to-service calls, long-term automation |

Every endpoint has its own permission code; the list is visible in the GUI's permission group editor. The endpoint list is available via `GET /api/v1/apidoc`, and all MCP tools can also be called through `POST /api/x/<tool name>`.

```bash
BASE=https://127.0.0.1:8443

# Log in for a JWT (add -k for self-signed certificates)
TOKEN=$(curl -sk $BASE/api/v1/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"username":"admin","password":"<password>"}' | jq -r .data.token)

# Export a Word report
curl -sk "$BASE/api/report/export" -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"TaskIde":"<task ID>","Format":"docx","Lang":"cn"}' | jq -r .data.Data.Data | base64 -d > report.docx
```

### CI/CD Gate

Two endpoints for pipelines: `POST /api/v1/ci/scan` creates a scan task, and `GET|POST /api/v1/ci/gate` performs the gate check.

```bash
TSS_KEY=tss-xxxxxxxx

# Create a scan task (StartNow defaults to true: queued and started immediately)
TASK=$(curl -sk -X POST "$BASE/api/v1/ci/scan" -H "X-Api-Key: $TSS_KEY" \
  -H 'Content-Type: application/json' \
  -d '{"Urls":["https://staging.example.com"],"TaskName":"ci-main-1234"}')
TASKIDE=$(echo "$TASK" | jq -r '.data.TaskIde')

# Gate check: FailOn is a comma list of critical/high/medium/low, default critical,high
GATE=$(curl -sk "$BASE/api/v1/ci/gate" -H "X-Api-Key: $TSS_KEY" \
  -H 'Content-Type: application/json' \
  -d '{"TaskIde":"'$TASKIDE'","FailOn":"critical,high"}')
echo "$GATE" | jq -r '.data.Finished, .data.Gate, .data.Reasons[]?'
# Poll until .data.Finished=true; .data.Gate=pass means passed
```

`Gate` is `pass` / `fail` / `pending`: while the task is unfinished it returns `pending` with `Finished=false`; just retry later. A full example is in GUI "Settings > API Settings > CI/CD Integration".

### MCP

The MCP service is based on Streamable HTTP (protocol version `2025-06-18`) and exposes most of the system's capabilities as tools, covering 20+ domains — tasks, vulnerabilities, code audit, asset mapping, AI penetration, nodes, POCs, fingerprinting, the OOB platform, brute force, stress testing, plugins, and more — 200+ tools in total.

| Item | Value |
|---|---|
| Endpoint | `https://<controller IP>:8443/mcp` (self-signed; clients must skip certificate verification) |
| Auth | `X-Api-Key: <API Key>` or `Authorization: Bearer <JWT>` |
| Permissions | callers need the `mcp:read` / `mcp:write` permission codes; write tools require `mcp:write` |
| Transport | SSE downstream streams supported (server push and progress notifications) |

To enable: in the GUI's "MCP Interface" page, toggle "Enable MCP Service" and click "Save & Restart Service"; or set `ctl.api.mcp.enabled` in the config. Client configuration example:

```json
{
  "mcpServers": {
    "testsecscan": {
      "url": "https://127.0.0.1:8443/mcp",
      "headers": { "X-Api-Key": "tss-xxxxxxxx" },
      "transport": "http"
    }
  }
}
```

## POC Templates

### Template Types

| Type | Location (under the controller directory) | Notes |
|---|---|---|
| YAML | `poc/yaml/**/*.yaml` | Declarative, describes request steps and match rules; the largest population |
| Go | `poc/go/<VulnIde>.go` | Hot-loaded by the interpreter, suited to complex verification logic |
| WASM | `poc/wasm/` | Runs in a sandbox; must be signed before loading |

### YAML Template Example

Built-in template "JBoss JMX Console Unauthenticated Access" (excerpt):

```yaml
VulnIde: vuln-cve-2010-0738
CVEId: CVE-2010-0738
ScanCategory: web
Level: high
Enabled: true
TestDepth: single-domain
RequestConfigs:
  - Method: GET
    Url: /jmx-console/
    Remark: JBoss 4/5/6 JMX management console entry; directly accessible when authentication is not configured
  - Method: GET
    Url: /web-console/
MatchRules:
  - MatchType: text             # text / regex / hex / status / expr / time / similarity / oob
    ResponseIndex: -100         # -100 = any response, -1 = the last one, 0..n = response of the n-th request
    Target: body
    Condition: contains_any     # contains / not_contains / equals / contains_any / regex, etc.
    Content: |-
      JMX Agent View
      JMX Management Console
      HtmlAdaptor
    Logic: and
```

`Url` supports placeholders like `{{BaseURL}}`, `{{scheme}}` / `{{host}}` / `{{port}}`; templates fall into web vulnerability templates and host vulnerability templates (the latter are driven by component probes and additionally carry protocol parsing and CVE version-range rules).

### Recommended Workflow

1. Write templates in the editor on the "POC Template List" page, or grab ready-made ones from the "POC Store".
2. Use "Test & Verify" to run a single-shot test against the target.
3. When creating a task, curate a few POCs for a targeted scan (the `PocIds` parameter in API / MCP), or save them as a scan template for reuse.

## Building from Source

### Repository Layout

| Directory | Description | Open Source |
|---|---|---|
| `TestSecScanGui` | Desktop GUI (Electron + Vue 3 + TypeScript) | Yes |
| `TestSecScanClient` | Scan node | Yes |
| `TestSecScanAiAgent` | AI penetration agent | Yes |
| `TestSecTcpSec` | Shared library: mTLS transport, certificates, CLI help | Yes |
| `TestSecScanUpdater` | Upgrade replacement executor | Yes |
| `TestSecBuild` | Release build tool | Yes |
| `TestSecController` | Controller | No (ships as a binary in release packages) |
| `TestSecVulnService` | Official cloud service | No |

The controller and the official cloud service are not part of the open-source repository. The controller ships as a binary with the official release packages (bundled in the GUI installer), so **using the official release gives you the full feature set**. When building from this repository yourself, the build tool automatically skips missing components: you can build the scan node, AI agent, updater, and GUI, but the GUI package you build will not bundle a controller — use the official release for the full standalone experience; a self-built scan node or AI agent can register against an existing controller.

### Build Environment

| Dependency | Version | Notes |
|---|---|---|
| Go | 1.26+ | Workspace `go.work` declares `go 1.26.0`; all components are pure Go (`CGO_ENABLED=0`) and can be cross-compiled on any host |
| Node.js | ≥ 22.6 | Only needed for building the GUI |
| pnpm | 11.22.0 | Package manager of the GUI project |
| Xcode Command Line Tools | — | Only needed when building the GUI on a macOS host |

```bash
go env -w GOPROXY=https://goproxy.cn,direct   # set a module proxy as needed
```

### Using TestSecBuild (Recommended)

`TestSecBuild` locates the repository root by walking up from the current directory to find `go.work`; it builds the binaries for the controller, scan node, AI agent, and updater, plus the GUI installer / portable packages, and organizes the artifacts.

```bash
cd TestSecBuild
go run . --version 1.4.0 --list                 # preview which targets this run would build (no actual build)
go run . --version 1.4.0                       # full: all targets producible on this host
go run . --version 1.4.0 --skip-gui            # only the Go binaries (scan node / AI agent / updater, etc.)
go run . --version 1.4.0 --targets windows/amd64     # only this platform's artifacts
go run . --version 1.4.0 --targets gui/windows/amd64 # only the GUI (auto-includes the platform's Go components)
go run . --version 1.4.0 --out D:/out          # custom artifact root
```

Artifact layout:

```
release/<version>/<component>/<os>/<arch>/<form>/
  controller/windows/amd64/binary/TestSecController.exe   # .sha256.txt sidecar included
  gui/windows/amd64/portable/*.zip                         # portable
  gui/windows/amd64/installer/*.exe                        # NSIS installer
```

Go binaries cover 7 targets: Windows amd64 / 386 / arm64, Linux amd64 / arm64, macOS amd64 / arm64. The GUI's Windows artifacts (installer + portable) and Linux portable can be built on Windows or Linux hosts; **macOS packages can only be built on a macOS host** and are listed in the final SKIP summary on other hosts.

### Building a Single Component Manually

```bash
# Scan node
cd TestSecScanClient && CGO_ENABLED=0 go build -o TestSecScanClient ./cmd

# AI penetration agent
cd TestSecScanAiAgent && CGO_ENABLED=0 go build -o TestSecScanAiAgent ./cmd
```

### GUI Development

```bash
cd TestSecScanGui
pnpm install
pnpm dev      # start in dev mode
pnpm build    # vite build + electron-builder
pnpm test     # unit tests
```

In dev mode the local controller / scan node / AI agent are not launched, and DevTools open by default (disable under "Settings > Run Configuration > Developer Mode"). To debug the three components together, use the `--components` / `--with-components` launch flags, or point the environment variable `TSS_COMPONENTS_DIR` at a components directory.

## Upgrades

- **Online upgrade**: check and apply updates on the GUI "Upgrade" page. The upgrade manifest comes from the official cloud service with signature verification; the controller relays it to all components, and the GUI supports self-push local replacement (disable with `selfpush.enabled: false`).
- **Offline upgrade**: rename the portable zip from the release package to `TestSecScan-update.zip`, place it together with its `.sha256.txt` checksum file in the install root, and the updater performs the replacement.
- The database can be upgraded directly from version 1.4.2 (before host scanning shipped) to the current version.

## FAQ

**Node reports "source IP not in allowlist"**
Add the node's IP (or CIDR) to `ctl.AllowSourceIPs`.

**Node fails to enroll**
First check the "source IP allowlist" verdict in the controller log: when the allowlist is non-empty, only listed IPs are allowed, and an unlisted node IP receives `403 ip_not_allowed` — regardless of whether `-reg` took effect. Also confirm the enrollment window has not expired; re-run `enroll open` if the window is closed or expired.

**Fresh deployment, can't find the enrollment passphrase**
On the very first start of a fresh deployment, the controller automatically opens a one-time 2-hour enrollment window; the passphrase is printed once with that log entry (`Ctl.TcpSec-70`), and can also be viewed in the GUI settings page under "Open Enrollment". Re-run `enroll open` once the window is closed or expired.

**Same node can't connect after changing IPs**
The controller rejects "the same node identity connecting from a different source IP" (`duplicate_identity`), which typically happens when an entire node directory was copied to another machine, or the node's egress IP changed. This is an anti-certificate-misuse mechanism: restore the original egress IP, or run `node revoke <UUID>` on the controller and re-enroll the node.

**Certificate `altnames` mismatch**
On first enrollment, nodes automatically learn the connection address and write it into the certificate SAN. If the error persists, check whether an intermediate reverse proxy rewrites the Host.

**Port already in use**
Edit `ctl.TcpSec.ListenPort` and restart the controller; update `-controller` on nodes accordingly.

**API / MCP not reachable by default**
HTTP API and MCP are disabled by default and must be enabled in the config or the GUI. MCP uses a self-signed certificate — enable "ignore TLS verification" in the client, or enable plaintext HTTP under "Settings > API Settings".

**Switching databases**
Set `ctl.DBConf.DatabaseType` to `mysql` or `postgres` and fill in the connection info; the database is created automatically if missing, and the account needs database-creation privileges.

**CLI output language**
Follows the config or system language by default; force it with the environment variable `TSS_CLI_LANG=cn|en`.

## Compliance Notice

- This software is a professional security testing tool and **may only be used in security testing scenarios with explicit written authorization** (e.g. internal corporate security assessments, authorized penetration testing, CTF and educational labs).
- Scanning, probing, or penetration testing of any computer information system without authorization may violate laws and regulations such as the Cybersecurity Law of the People's Republic of China, the Data Security Law of the People's Republic of China, and the Criminal Law of the People's Republic of China.
- Users must ensure they operate within the authorized scope and are responsible for their own actions; consequences of misuse are borne by the user.
- On first launch you must accept the User Agreement and Privacy Policy, available at <https://www.xsssql.com>.

## License

<!-- TODO: the repository does not currently include a LICENSE file; describe the actual licensing terms here. -->
