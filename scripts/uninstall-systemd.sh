#!/usr/bin/env sh
set -eu

if [ "$(id -u)" -ne 0 ]; then
  echo "Run this uninstaller as root." >&2
  exit 1
fi

systemctl disable --now qnap-status 2>/dev/null || true
rm -f /etc/systemd/system/qnap-status.service
rm -f /usr/local/bin/qnap-status
systemctl daemon-reload

echo "Removed qnap-status binary and systemd unit."
echo "Configuration was left at /etc/qnap-status.env; remove it manually if no longer required."
