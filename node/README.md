# wolf-node (probe)

Cross-platform monitoring agent written in Go. Samples the host and reports to a
[`master`](../master) over **websocket** (default) or **http** (fallback for
masters sitting behind a proxy that can't carry WebSockets). Inspired by
[komari-monitor-rs](https://github.com/GenshinMinecraft/komari-monitor-rs).

## Collected metrics

| Group   | Fields |
|---------|--------|
| CPU     | usage % averaged between reports, split into user / system / steal / I/O wait, every core, temperature, model, physical / logical cores |
| GPU     | model, usage %, temperature (NVIDIA through `nvidia-smi`, AMD through sysfs) |
| Memory  | total / used / used % (cache and buffers count as free, like htop), cache, ZFS cache, swap total / used |
| Disk    | total / used / used % of every local filesystem or pool, **IO read & write** of every physical disk |
| Network | sent / recv bytes and up / down speed of every physical interface |
| Processes | the ten programs using the most CPU and the ten using the most memory |
| System  | OS name (also Proxmox VE, Synology, fnOS, Android), kernel, virtualization, public IPv4 / IPv6, uptime, load average (Linux), TCP / UDP connection count, process count |

Per-second rates (disk IO, network) are derived on the node from the delta
between two cumulative samples.

Each disk counts once however often it is mounted: ZFS datasets are added up per
pool, and a btrfs subvolume with a qgroup limit reports that limit. The public
addresses come from an external echo service, asked every 30 minutes. The master
stores them but never sends them to the browser.

Processes are grouped by program and Docker container (or Proxmox VE guest), and
memory they share counts once. Only the program's name leaves the machine, plus the
script file for interpreters (`node server.js`): other arguments can hold
passwords. Nothing of this is sent to guests of the dashboard.

## One-click install

Installs a prebuilt binary as a system service. `-e` is the master endpoint,
`-t` the node token (Komari-compatible flags).

**Linux / macOS**

```sh
wget -qO- https://raw.githubusercontent.com/LangYa466/Wolf-Monitor/main/node/install.sh \
  | sudo bash -s -- -e https://lg.langya.io -t YOUR_TOKEN
```

**Windows** (elevated PowerShell)

```powershell
powershell.exe -NoProfile -ExecutionPolicy Bypass -Command "[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12; iwr 'https://raw.githubusercontent.com/LangYa466/Wolf-Monitor/main/node/install.ps1' -UseBasicParsing -OutFile 'install.ps1'; & '.\install.ps1' '-e' 'https://lg.langya.io' '-t' 'YOUR_TOKEN'"
```

**Optional GitHub proxy** (faster downloads in some regions) — append
`-p https://hk.gh-proxy.com` (Linux) or `'-Proxy' 'https://hk.gh-proxy.com'` (Windows).

Other flags: `-T http` (transport, use when the master can't proxy WebSockets), `-i 5` (interval),
`-V v1.0.0` (pin a release). Binaries come from the repo's GitHub Releases
(built by `.github/workflows/release.yml`).

## Build

```sh
# native
go build -o wolf-node .

# Linux amd64
GOOS=linux   GOARCH=amd64 go build -o wolf-node       .
# Linux arm64
GOOS=linux   GOARCH=arm64 go build -o wolf-node-arm64 .
# Windows amd64
GOOS=windows GOARCH=amd64 go build -o wolf-node.exe   .
```

No CGO required — the binaries are static and self-contained.

## Configure

Resolution order (later overrides earlier): defaults → `config.json` → env vars → flags.

```sh
# flags
./wolf-node -master wss://master.example.com -token SECRET -interval 3

# env
WOLF_MASTER=wss://master.example.com WOLF_TOKEN=SECRET ./wolf-node

# file (copy config.example.json -> config.json)
./wolf-node                # reads ./config.json
WOLF_CONFIG=/etc/wolf.json ./wolf-node
```

| Key | Flag | Env | Default | Notes |
|-----|------|-----|---------|-------|
| master | `-master` | `WOLF_MASTER` | `ws://127.0.0.1:8080` | `ws://`, `wss://`, `http://`, or `https://` — auto-normalised per transport |
| token | `-token` | `WOLF_TOKEN` | _(empty)_ | shared secret, must match master's `NODE_TOKEN` |
| transport | `-transport` | `WOLF_TRANSPORT` | `ws` | `ws` or `http`. Use `http` when the master sits behind a proxy that can't carry WebSockets. |
| interval | `-interval` | `WOLF_INTERVAL` | `3` | seconds between reports |
| insecure | `-insecure` | `WOLF_INSECURE` | `false` | skip TLS verification |

### Detection options

Everything is detected automatically. These options override that; their names
match komari-agent. Each one is a flag, an env var (`-month-rotate` →
`WOLF_MONTH_ROTATE`) and a `config.json` key (`month_rotate`).

On an installed node, put them in `config.json` next to the binary
(`/opt/wolf/config.json`, on Windows `%ProgramData%\wolf\config.json`) and restart
the service. Self-updates rewrite the service file but leave that file alone.

```json
{ "month_rotate": 1, "exclude_nics": "eth1" }
```

| Flag | Effect |
|------|--------|
| `-include-nics`, `-exclude-nics` | Network interfaces to count, comma-separated, `*` wildcard. An include list replaces the automatic choice. |
| `-month-rotate` | Restart the traffic totals on this day of every month (1–31). |
| `-include-mountpoint` | Count only these mount points, semicolon-separated. |
| `-zfs-pools` | Count these pools with `zpool list` (raw size, including parity). `*` for all. |
| `-disk-total` | Report this size (`20G`) and scan files for the used space, for containers whose filesystem reports the whole host disk. |
| `-disable-btrfs-quota` | Ignore btrfs qgroup limits. |
| `-memory-include-cache` | Count cache and buffers as used. |
| `-cgroup-cpu`, `-cgroup-memory` | Measure against the container's limits. |
| `-gpu=false` | Stop sampling GPU usage and temperature. |
| `-processes=false` | Stop reporting processes. |
| `-custom-ipv4`, `-custom-ipv6` | Report these addresses instead of looking them up. |
| `-get-ip-addr-from-nic` | Read the addresses from the network interfaces. |

The hardened service can only scan files it may read. For `-disk-total`, let it
see everything with a drop-in (`systemctl edit wolf-node`):

```ini
[Service]
ProtectHome=read-only
CapabilityBoundingSet=CAP_DAC_READ_SEARCH
```

## Latency monitoring

The node also pulls **TCP/ICMP latency probes** assigned to it from the master
(`GET /api/tasks`) and reports samples back (`POST /api/ping`) — both over HTTP,
regardless of the metrics transport. No extra config needed; assign monitors to
this host from the master's **Settings** page.

- **TCP** probes measure connect time to `host:port` (bare host → `:80`).
- **ICMP** probes send one echo. On **Windows** this needs privileged raw
  sockets (run elevated). On **Linux**, unprivileged ping works if
  `net.ipv4.ping_group_range` permits it, otherwise run as root or set
  `WOLF_ICMP_PRIVILEGED=1` and grant the binary `CAP_NET_RAW`.

## Transport choice

- **ws** — the node holds a persistent websocket to `/api/ws/node`. Use this
  with a self-hosted master (`npm run start:ws`). Lowest latency, auto-reconnect.
- **http** — the node POSTs each sample to `/api/report`. Use this when the
  master is behind a proxy / CDN tier that can't carry a persistent WebSocket.

## Run as a service (Linux, systemd)

```ini
# /etc/systemd/system/wolf-node.service
[Unit]
Description=wolf node
After=network-online.target

[Service]
ExecStart=/opt/wolf/wolf-node -master wss://master.example.com -token SECRET
Restart=always
RestartSec=5

[Install]
WantedBy=multi-user.target
```

```sh
sudo systemctl enable --now wolf-node
```

On Windows, run with [NSSM](https://nssm.cc/) or Task Scheduler, or just launch
`wolf-node.exe -master ... -token ...`.
