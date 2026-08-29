# Glance QNAP Status

A lightweight QNAP status extension for [Glance](https://github.com/glanceapp/glance).

`qnap-status` reads system information from a QNAP NAS over SNMP, caches it locally, and exposes both a native Glance extension endpoint and a JSON API.

## Features

- CPU utilisation
- System temperature
- Fan RPM
- RAID/storage usage
- Disk temperatures
- Disk health
- SNMPv3 `authPriv` support
- Optional SNMPv2c support
- Native Glance `extension` endpoint
- JSON `/status` endpoint
- `/health` endpoint
- Single Go binary
- systemd and Docker installation options
- No SNMP credentials in Glance configuration

## Compatibility

The initial OID profile is based on QNAP's enterprise MIB under `1.3.6.1.4.1.24681` and has been tested against:

- QNAP TS-269 series
- QTS 4.3.4
- SNMPv3 using HMAC-SHA and CBC-DES

Other QNAP models and newer QTS/QuTS hero releases may expose the same OIDs and work without changes, but they are not yet verified. Compatibility reports are welcome.

> **Security note:** DES is obsolete cryptography. It is supported because some older QNAP firmware only offers SHA + DES for SNMPv3 privacy. Use AES when your NAS supports it, and keep SNMP restricted to a trusted management/LAN network.

## Architecture

```text
QNAP SNMP ──> qnap-status ──> /widget ──> Glance extension
                         └──> /status  ──> JSON
```

The helper polls the NAS every 30 seconds by default and Glance reads cached values from the local helper.

# Installation

The recommended installation method is a prebuilt GitHub release.

## Requirements

- Linux
- Glance
- SNMP enabled on the QNAP NAS
- systemd for the native installation method
- `curl`

## 1. Configure SNMP on QNAP

Enable SNMP in QTS and create a read-only SNMP user.

SNMPv3 with authentication and privacy (`authPriv`) is recommended.

Record:

- QNAP host name or IP
- SNMP username
- authentication password
- privacy password
- authentication protocol
- privacy protocol

For the tested TS-269/QTS 4.3.4 configuration the available secure mode is SHA + DES.

Before installing this extension, verify SNMP from another machine if possible, for example with `snmpget` or `snmpwalk`.

## 2. Download the release binary

Check your architecture:

```bash
uname -m
```

Typical mappings:

```text
x86_64  -> amd64
aarch64 -> arm64
```

For x86-64:

```bash
curl -L -o qnap-status \
  https://github.com/craigchandler/glance-qnap-status/releases/latest/download/qnap-status-linux-amd64
```

For ARM64:

```bash
curl -L -o qnap-status \
  https://github.com/craigchandler/glance-qnap-status/releases/latest/download/qnap-status-linux-arm64
```

Install it:

```bash
sudo install -m 0755 qnap-status /usr/local/bin/qnap-status
rm qnap-status
```

Verify the release version:

```bash
qnap-status --version
```

## 3. Install the configuration

```bash
sudo curl -L \
  -o /etc/qnap-status.env \
  https://raw.githubusercontent.com/craigchandler/glance-qnap-status/main/.env.example
sudo chmod 600 /etc/qnap-status.env
```

Edit it:

```bash
sudo editor /etc/qnap-status.env
```

At minimum set:

```dotenv
QNAP_HOST=192.168.1.50
QNAP_SNMP_VERSION=3
QNAP_SNMP_USER=glance
QNAP_SNMP_AUTH_PASSWORD=change-me
QNAP_SNMP_PRIV_PASSWORD=change-me
QNAP_SNMP_AUTH_PROTOCOL=SHA
QNAP_SNMP_PRIV_PROTOCOL=DES
```

Optionally set the QNAP web interface URL so clicking the widget title opens the NAS:

```dotenv
QNAP_URL=https://192.168.1.50/
```

## 4. Install the systemd service

```bash
sudo curl -L \
  -o /etc/systemd/system/qnap-status.service \
  https://raw.githubusercontent.com/craigchandler/glance-qnap-status/main/systemd/qnap-status.service

sudo systemctl daemon-reload
sudo systemctl enable --now qnap-status
```

Check it:

```bash
systemctl status qnap-status
```

Verify the local API:

```bash
curl http://127.0.0.1:8787/health
curl http://127.0.0.1:8787/status
```

## 5. Add the extension to Glance

The extension returns HTML. Glance therefore requires `allow-potentially-dangerous-html: true` for this widget.

Add this where you want the widget to appear:

```yaml
- type: extension
  url: http://127.0.0.1:8787/widget
  cache: 30s
  allow-potentially-dangerous-html: true
```

You can also download the supplied snippet and include it from your Glance configuration.

If your main config is `/etc/glance.yml`:

```bash
sudo curl -L \
  -o /etc/qnap-status.yml \
  https://raw.githubusercontent.com/craigchandler/glance-qnap-status/main/glance/qnap-status.yml
```

Then:

```yaml
widgets:
  - $include: /etc/qnap-status.yml
```

Restart Glance after changing its configuration:

```bash
sudo systemctl restart glance
```

# Configuration reference

| Variable | Default | Description |
| --- | --- | --- |
| `QNAP_HOST` | required | QNAP host name or IP |
| `QNAP_SNMP_PORT` | `161` | SNMP UDP port |
| `QNAP_SNMP_VERSION` | `3` | `3` or `2c` |
| `QNAP_SNMP_USER` | required for v3 | SNMPv3 user |
| `QNAP_SNMP_AUTH_PASSWORD` | required for v3 | SNMPv3 authentication password |
| `QNAP_SNMP_PRIV_PASSWORD` | required for v3 | SNMPv3 privacy password |
| `QNAP_SNMP_AUTH_PROTOCOL` | `SHA` | `SHA` or `MD5` |
| `QNAP_SNMP_PRIV_PROTOCOL` | `DES` | `DES` or `AES` |
| `QNAP_SNMP_COMMUNITY` | unset | SNMPv2c community |
| `QNAP_URL` | unset | URL opened when widget title is clicked |
| `WIDGET_TITLE` | `QNAP Status` | Glance widget title |
| `LISTEN_ADDR` | `127.0.0.1:8787` | Helper HTTP listen address |
| `QNAP_REFRESH_INTERVAL` | `30s` | SNMP polling interval |
| `QNAP_SNMP_TIMEOUT` | `5s` | SNMP request timeout |

# API

## `GET /health`

Returns `ok` after at least one successful SNMP poll. Returns HTTP 503 if no successful data is available.

## `GET /status`

Returns cached QNAP status as JSON.

Example:

```json
{
  "host": "xander.local",
  "cpu": 4.2,
  "systemTemp": 48,
  "fanRpm": 1864,
  "volume": {
    "totalGiB": 2770.5,
    "freeGiB": 1348.3,
    "usedGiB": 1422.2,
    "usedPercent": 51.3,
    "status": "Ready"
  },
  "disks": [
    {"name": "HDD1", "temperature": 36, "health": "GOOD"},
    {"name": "HDD2", "temperature": 33, "health": "GOOD"}
  ]
}
```

## `GET /widget`

Returns the rendered Glance extension HTML with these response headers:

```text
Widget-Title: QNAP Status
Widget-Content-Type: html
Widget-Title-URL: <QNAP_URL, when configured>
```

# Docker

Clone the repository:

```bash
git clone https://github.com/craigchandler/glance-qnap-status.git
cd glance-qnap-status
cp .env.example .env
```

Edit `.env` with the NAS and SNMP credentials, then:

```bash
docker compose up -d --build
```

The supplied Compose file exposes the helper only on host loopback:

```text
127.0.0.1:8787 -> container:8787
```

If Glance runs in another container, place both services on the same Docker network and use the service name, for example:

```yaml
- type: extension
  url: http://qnap-status:8787/widget
  cache: 30s
  allow-potentially-dangerous-html: true
```

# Build from source

Requirements:

- Go 1.23+
- Git
- Make

```bash
git clone https://github.com/craigchandler/glance-qnap-status.git
cd glance-qnap-status
make test
make vet
make build
```

Run locally using environment variables or an exported `.env` file:

```bash
set -a
. ./.env
set +a
./qnap-status
```

For a systemd install from the source checkout:

```bash
sudo ./scripts/install-systemd.sh
sudo editor /etc/qnap-status.env
sudo systemctl enable --now qnap-status
```

# Troubleshooting

Check service status:

```bash
systemctl status qnap-status
```

View logs:

```bash
journalctl -u qnap-status -n 50 --no-pager
```

Test the helper directly:

```bash
curl -v http://127.0.0.1:8787/status
```

If Glance displays plain HTML text instead of a rendered widget, ensure the extension contains:

```yaml
allow-potentially-dangerous-html: true
```

If `/status` fails, verify the SNMP credentials, QNAP firewall/access rules, selected SNMP protocols and connectivity to UDP port 161.

# OID profile

The initial release uses the following legacy QNAP enterprise OIDs:

| Metric | OID |
| --- | --- |
| CPU load | `1.3.6.1.4.1.24681.1.2.1.0` |
| System temperature | `1.3.6.1.4.1.24681.1.4.1.1.1.1.1.2.1.7.1` |
| Fan RPM | `1.3.6.1.4.1.24681.1.3.15.1.3.1` |
| Volume total | `1.3.6.1.4.1.24681.1.3.17.1.4.1` |
| Volume free | `1.3.6.1.4.1.24681.1.3.17.1.5.1` |
| Volume status | `1.3.6.1.4.1.24681.1.3.17.1.6.1` |
| HDD1 temperature | `1.3.6.1.4.1.24681.1.3.11.1.3.1` |
| HDD2 temperature | `1.3.6.1.4.1.24681.1.3.11.1.3.2` |
| HDD1 health | `1.3.6.1.4.1.24681.1.3.11.1.7.1` |
| HDD2 health | `1.3.6.1.4.1.24681.1.3.11.1.7.2` |

If these OIDs do not exist on your model, please open an issue with the QNAP model and firmware version plus relevant `snmpwalk` output. Remove host names, IP addresses, usernames and any other identifying details before posting. Never post SNMP passwords or community strings.

# Updating

For a release installation, download the latest binary for your architecture and replace `/usr/local/bin/qnap-status`, then restart the service:

```bash
sudo systemctl restart qnap-status
```

Your `/etc/qnap-status.env` is preserved unless a release notes a configuration change.

# Uninstall

```bash
sudo systemctl disable --now qnap-status
sudo rm -f /etc/systemd/system/qnap-status.service
sudo rm -f /usr/local/bin/qnap-status
sudo systemctl daemon-reload
```

Remove `/etc/qnap-status.env` manually if you also want to remove the saved configuration and credentials.

# Security

- SNMP credentials are stored outside Glance in `/etc/qnap-status.env`.
- The native helper listens only on `127.0.0.1` by default.
- `/etc/qnap-status.env` should be mode `0600`.
- Prefer SNMPv3 `authPriv` over SNMPv2c.
- Prefer AES over DES when supported by your QNAP firmware.
- Do not expose the helper HTTP service beyond the host unless required.

# Community widget submission

Because this project requires a companion service to query and normalize SNMP data, it is intended to be listed in `glanceapp/community-widgets` as an **extension**, rather than submitted as a standalone `custom-api` widget.

Suggested entry:

```yaml
- title: QNAP Status
  url: https://github.com/craigchandler/glance-qnap-status
  description: Display QNAP NAS CPU, temperature, storage, fan and disk health using SNMP.
  author: craigchandler
```

# License

MIT License. See [LICENSE](LICENSE).
