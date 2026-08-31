// cmd/qnap-status/mdns.go
package main

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"strings"
	"time"

	"github.com/pion/mdns/v2"
	"golang.org/x/net/ipv4"
)

func resolveSNMPTarget(host string, timeout time.Duration) (string, error) {
	host = strings.TrimSpace(host)

	if host == "" {
		return "", fmt.Errorf("empty host")
	}

	if ip, err := netip.ParseAddr(host); err == nil {
		return ip.String(), nil
	}

	if !strings.HasSuffix(strings.ToLower(host), ".local") {
		return host, nil
	}

	addr, err := resolveMDNS(host, timeout)
	if err != nil {
		return "", fmt.Errorf("resolve mDNS host %q: %w", host, err)
	}

	return addr.String(), nil
}

func resolveMDNS(host string, timeout time.Duration) (netip.Addr, error) {
	if timeout <= 0 {
		timeout = 5 * time.Second
	}

	mdnsAddr, err := net.ResolveUDPAddr("udp4", mdns.DefaultAddressIPv4)
	if err != nil {
		return netip.Addr{}, fmt.Errorf("resolve mDNS multicast address: %w", err)
	}

	conn, err := net.ListenUDP("udp4", mdnsAddr)
	if err != nil {
		return netip.Addr{}, fmt.Errorf("listen for mDNS: %w", err)
	}

	packetConn := ipv4.NewPacketConn(conn)

	mdnsConn, err := mdns.Server(packetConn, nil, &mdns.Config{
		Name: "qnap-status",
	})
	if err != nil {
		_ = conn.Close()
		return netip.Addr{}, fmt.Errorf("create mDNS resolver: %w", err)
	}
	defer mdnsConn.Close()

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	_, addr, err := mdnsConn.QueryAddr(
		ctx,
		strings.TrimSuffix(host, "."),
	)
	if err != nil {
		return netip.Addr{}, err
	}

	if !addr.IsValid() {
		return netip.Addr{}, fmt.Errorf("no address returned")
	}

	return addr, nil
}
