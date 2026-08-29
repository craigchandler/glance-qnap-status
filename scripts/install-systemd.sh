#!/usr/bin/env sh
set -eu

if [ "$(id -u)" -ne 0 ]; then
  echo "Run this installer as root (for example: sudo ./scripts/install-systemd.sh)" >&2
  exit 1
fi

ROOT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
BINARY=${BINARY_PATH:-"$ROOT_DIR/qnap-status"}

if [ ! -x "$BINARY" ]; then
  echo "Binary not found at $BINARY" >&2
  echo "Build it first with: make build" >&2
  exit 1
fi

install -Dm755 "$BINARY" /usr/local/bin/qnap-status
install -Dm644 "$ROOT_DIR/systemd/qnap-status.service" /etc/systemd/system/qnap-status.service

if [ ! -f /etc/qnap-status.env ]; then
  install -Dm600 "$ROOT_DIR/.env.example" /etc/qnap-status.env
  echo "Created /etc/qnap-status.env. Edit the QNAP host and SNMP credentials before starting the service."
else
  echo "Keeping existing /etc/qnap-status.env."
fi

systemctl daemon-reload

echo "Installed qnap-status."
echo "Edit /etc/qnap-status.env, then run: systemctl enable --now qnap-status"
