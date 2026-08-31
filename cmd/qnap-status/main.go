package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gosnmp/gosnmp"
)

var version = "dev"

const (
	oidCPU         = ".1.3.6.1.4.1.24681.1.2.1.0"
	oidSystemTemp  = ".1.3.6.1.4.1.24681.1.4.1.1.1.1.1.2.1.7.1"
	oidFanRPM      = ".1.3.6.1.4.1.24681.1.3.15.1.3.1"
	oidVolName     = ".1.3.6.1.4.1.24681.1.3.17.1.2.1"
	oidVolFS       = ".1.3.6.1.4.1.24681.1.3.17.1.3.1"
	oidVolTotal    = ".1.3.6.1.4.1.24681.1.3.17.1.4.1"
	oidVolFree     = ".1.3.6.1.4.1.24681.1.3.17.1.5.1"
	oidVolStatus   = ".1.3.6.1.4.1.24681.1.3.17.1.6.1"
	oidDisk1Temp   = ".1.3.6.1.4.1.24681.1.3.11.1.3.1"
	oidDisk2Temp   = ".1.3.6.1.4.1.24681.1.3.11.1.3.2"
	oidDisk1Health = ".1.3.6.1.4.1.24681.1.3.11.1.7.1"
	oidDisk2Health = ".1.3.6.1.4.1.24681.1.3.11.1.7.2"
)

type config struct {
	Host            string
	Port            uint16
	Community       string
	SNMPVersion     string
	User            string
	AuthPassword    string
	PrivPassword    string
	AuthProtocol    string
	PrivProtocol    string
	ListenAddr      string
	RefreshInterval time.Duration
	SNMPTimeout     time.Duration
	QNAPURL         string
	Title           string
}

type diskStatus struct {
	Name        string `json:"name"`
	Temperature int    `json:"temperature"`
	Health      string `json:"health"`
}

type volumeStatus struct {
	Name        string  `json:"name,omitempty"`
	FileSystem  string  `json:"fileSystem,omitempty"`
	TotalGiB    float64 `json:"totalGiB"`
	FreeGiB     float64 `json:"freeGiB"`
	UsedGiB     float64 `json:"usedGiB"`
	UsedPercent float64 `json:"usedPercent"`
	Status      string  `json:"status"`
}

type qnapStatus struct {
	Host       string       `json:"host"`
	CPU        float64      `json:"cpu"`
	SystemTemp int          `json:"systemTemp"`
	FanRPM     int          `json:"fanRpm"`
	Volume     volumeStatus `json:"volume"`
	Disks      []diskStatus `json:"disks"`
	UpdatedAt  time.Time    `json:"updatedAt"`
}

type state struct {
	mu      sync.RWMutex
	status  qnapStatus
	err     error
	updated time.Time
}

func (s *state) set(st qnapStatus, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err == nil {
		s.status = st
		s.updated = time.Now()
	}
	s.err = err
}

func (s *state) get() (qnapStatus, error, time.Time) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.status, s.err, s.updated
}

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "--version", "-version", "version":
			fmt.Println(version)
			return
		}
	}

	cfg, err := loadConfig()
	if err != nil {
		log.Fatal(err)
	}

	log.Printf("qnap-status %s listening on http://%s", version, cfg.ListenAddr)
	log.Printf("qnap=%q snmp=%s refresh=%s", cfg.Host, cfg.SNMPVersion, cfg.RefreshInterval)

	st := &state{}
	refresh := func() {
		value, err := pollQNAP(cfg)
		if err != nil {
			log.Printf("poll failed: %v", err)
			st.set(qnapStatus{}, err)
			return
		}
		st.set(value, nil)
	}

	refresh()
	go func() {
		ticker := time.NewTicker(cfg.RefreshInterval)
		defer ticker.Stop()
		for range ticker.C {
			refresh()
		}
	}()

	mux := http.NewServeMux()
	mux.HandleFunc("/health", healthHandler(st))
	mux.HandleFunc("/status", statusHandler(st))
	mux.HandleFunc("/widget", widgetHandler(st, cfg))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		http.Redirect(w, r, "/widget", http.StatusTemporaryRedirect)
	})

	server := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Fatal(server.ListenAndServe())
}

func loadConfig() (config, error) {
	port, err := envUint16("QNAP_SNMP_PORT", 161)
	if err != nil {
		return config{}, err
	}
	refresh, err := envDuration("QNAP_REFRESH_INTERVAL", 30*time.Second)
	if err != nil {
		return config{}, err
	}
	timeout, err := envDuration("QNAP_SNMP_TIMEOUT", 5*time.Second)
	if err != nil {
		return config{}, err
	}

	cfg := config{
		Host:            strings.TrimSpace(os.Getenv("QNAP_HOST")),
		Port:            port,
		Community:       os.Getenv("QNAP_SNMP_COMMUNITY"),
		SNMPVersion:     strings.ToLower(env("QNAP_SNMP_VERSION", "3")),
		User:            os.Getenv("QNAP_SNMP_USER"),
		AuthPassword:    os.Getenv("QNAP_SNMP_AUTH_PASSWORD"),
		PrivPassword:    os.Getenv("QNAP_SNMP_PRIV_PASSWORD"),
		AuthProtocol:    strings.ToUpper(env("QNAP_SNMP_AUTH_PROTOCOL", "SHA")),
		PrivProtocol:    strings.ToUpper(env("QNAP_SNMP_PRIV_PROTOCOL", "DES")),
		ListenAddr:      env("LISTEN_ADDR", "127.0.0.1:8787"),
		RefreshInterval: refresh,
		SNMPTimeout:     timeout,
		QNAPURL:         os.Getenv("QNAP_URL"),
		Title:           env("WIDGET_TITLE", "QNAP Status"),
	}

	if cfg.Host == "" {
		return config{}, errors.New("QNAP_HOST is required")
	}
	switch cfg.SNMPVersion {
	case "3":
		if cfg.User == "" || cfg.AuthPassword == "" || cfg.PrivPassword == "" {
			return config{}, errors.New("SNMPv3 requires QNAP_SNMP_USER, QNAP_SNMP_AUTH_PASSWORD and QNAP_SNMP_PRIV_PASSWORD")
		}
	case "2c":
		if cfg.Community == "" {
			return config{}, errors.New("SNMPv2c requires QNAP_SNMP_COMMUNITY")
		}
	default:
		return config{}, fmt.Errorf("unsupported QNAP_SNMP_VERSION %q (use 3 or 2c)", cfg.SNMPVersion)
	}

	return cfg, nil
}

func pollQNAP(cfg config) (qnapStatus, error) {
	snmp, err := newSNMPClient(cfg)
	if err != nil {
		return qnapStatus{}, err
	}
	if err := snmp.Connect(); err != nil {
		return qnapStatus{}, fmt.Errorf("connect SNMP: %w", err)
	}
	defer snmp.Conn.Close()

	oids := []string{
		oidCPU, oidSystemTemp, oidFanRPM,
		oidVolName, oidVolFS, oidVolTotal, oidVolFree, oidVolStatus,
		oidDisk1Temp, oidDisk2Temp, oidDisk1Health, oidDisk2Health,
	}
	packet, err := snmp.Get(oids)
	if err != nil {
		return qnapStatus{}, fmt.Errorf("SNMP get: %w", err)
	}

	values := make(map[string]gosnmp.SnmpPDU, len(packet.Variables))
	for _, pdu := range packet.Variables {
		values[normalizeOID(pdu.Name)] = pdu
	}

	cpu, err := parsePercent(pduString(values[normalizeOID(oidCPU)]))
	if err != nil {
		return qnapStatus{}, fmt.Errorf("parse CPU: %w", err)
	}
	totalKiB, err := pduUint64(values[normalizeOID(oidVolTotal)])
	if err != nil {
		return qnapStatus{}, fmt.Errorf("parse volume total: %w", err)
	}
	freeKiB, err := pduUint64(values[normalizeOID(oidVolFree)])
	if err != nil {
		return qnapStatus{}, fmt.Errorf("parse volume free: %w", err)
	}
	totalGiB := float64(totalKiB) / 1024 / 1024
	freeGiB := float64(freeKiB) / 1024 / 1024
	usedGiB := totalGiB - freeGiB
	usedPercent := 0.0
	if totalGiB > 0 {
		usedPercent = usedGiB / totalGiB * 100
	}

	systemTemp, _ := pduInt(values[normalizeOID(oidSystemTemp)])
	fanRPM, _ := pduInt(values[normalizeOID(oidFanRPM)])
	d1Temp, _ := pduInt(values[normalizeOID(oidDisk1Temp)])
	d2Temp, _ := pduInt(values[normalizeOID(oidDisk2Temp)])

	return qnapStatus{
		Host:       cfg.Host,
		CPU:        cpu,
		SystemTemp: systemTemp,
		FanRPM:     fanRPM,
		Volume: volumeStatus{
			Name:        pduString(values[normalizeOID(oidVolName)]),
			FileSystem:  pduString(values[normalizeOID(oidVolFS)]),
			TotalGiB:    totalGiB,
			FreeGiB:     freeGiB,
			UsedGiB:     usedGiB,
			UsedPercent: usedPercent,
			Status:      pduString(values[normalizeOID(oidVolStatus)]),
		},
		Disks: []diskStatus{
			{Name: "HDD1", Temperature: d1Temp, Health: pduString(values[normalizeOID(oidDisk1Health)])},
			{Name: "HDD2", Temperature: d2Temp, Health: pduString(values[normalizeOID(oidDisk2Health)])},
		},
		UpdatedAt: time.Now(),
	}, nil
}

func newSNMPClient(cfg config) (*gosnmp.GoSNMP, error) {
	target, err := resolveSNMPTarget(cfg.Host, cfg.SNMPTimeout)
	if err != nil {
		return nil, err
	}

	client := &gosnmp.GoSNMP{
		Target:  target,
		Port:    cfg.Port,
		Timeout: cfg.SNMPTimeout,
		Retries: 1,
	}
	if cfg.SNMPVersion == "2c" {
		client.Version = gosnmp.Version2c
		client.Community = cfg.Community
		return client, nil
	}

	authProtocol, err := authProtocol(cfg.AuthProtocol)
	if err != nil {
		return nil, err
	}
	privProtocol, err := privProtocol(cfg.PrivProtocol)
	if err != nil {
		return nil, err
	}
	client.Version = gosnmp.Version3
	client.SecurityModel = gosnmp.UserSecurityModel
	client.MsgFlags = gosnmp.AuthPriv
	client.SecurityParameters = &gosnmp.UsmSecurityParameters{
		UserName:                 cfg.User,
		AuthenticationProtocol:   authProtocol,
		AuthenticationPassphrase: cfg.AuthPassword,
		PrivacyProtocol:          privProtocol,
		PrivacyPassphrase:        cfg.PrivPassword,
	}
	return client, nil
}

func authProtocol(v string) (gosnmp.SnmpV3AuthProtocol, error) {
	switch strings.ToUpper(v) {
	case "SHA", "SHA1":
		return gosnmp.SHA, nil
	case "MD5":
		return gosnmp.MD5, nil
	default:
		return gosnmp.NoAuth, fmt.Errorf("unsupported SNMP auth protocol %q", v)
	}
}

func privProtocol(v string) (gosnmp.SnmpV3PrivProtocol, error) {
	switch strings.ToUpper(v) {
	case "DES":
		return gosnmp.DES, nil
	case "AES", "AES128":
		return gosnmp.AES, nil
	default:
		return gosnmp.NoPriv, fmt.Errorf("unsupported SNMP privacy protocol %q", v)
	}
}

func healthHandler(st *state) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, err, updated := st.get()
		if err != nil || updated.IsZero() {
			http.Error(w, "unhealthy", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("ok\n"))
	}
}

func statusHandler(st *state) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		value, err, updated := st.get()
		if err != nil && updated.IsZero() {
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(value)
	}
}

func widgetHandler(st *state, cfg config) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		value, err, updated := st.get()
		w.Header().Set("Widget-Title", cfg.Title)
		if cfg.QNAPURL != "" {
			w.Header().Set("Widget-Title-URL", cfg.QNAPURL)
		}
		w.Header().Set("Widget-Content-Type", "html")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err != nil && updated.IsZero() {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = fmt.Fprintf(w, `<p class="color-negative">Unable to read QNAP status: %s</p>`, html.EscapeString(err.Error()))
			return
		}
		_, _ = w.Write([]byte(renderWidget(value, err)))
	}
}

func renderWidget(s qnapStatus, lastErr error) string {
	var b strings.Builder
	b.WriteString(`<div class="flex justify-between text-center">`)
	metric(&b, fmt.Sprintf("%.1f%%", s.CPU), "CPU")
	metric(&b, fmt.Sprintf("%d°C", s.SystemTemp), "SYSTEM")
	metric(&b, fmt.Sprintf("%.1f%%", s.Volume.UsedPercent), "STORAGE")
	metric(&b, strconv.Itoa(s.FanRPM), "FAN RPM")
	b.WriteString(`</div>`)

	b.WriteString(`<div class="margin-top-15">`)
	row(&b, "RAID volume", html.EscapeString(s.Volume.Status))
	row(&b, "Used", fmt.Sprintf("%.1f GiB / %.1f GiB", s.Volume.UsedGiB, s.Volume.TotalGiB))
	row(&b, "Free", fmt.Sprintf("%.1f GiB", s.Volume.FreeGiB))
	b.WriteString(`</div>`)

	b.WriteString(`<div class="margin-top-15">`)
	for _, d := range s.Disks {
		row(&b, html.EscapeString(d.Name), fmt.Sprintf("%s · %d°C", html.EscapeString(d.Health), d.Temperature))
	}
	b.WriteString(`</div>`)

	if lastErr != nil {
		b.WriteString(`<div class="margin-top-10 color-negative size-h6">Latest refresh failed; showing cached values.</div>`)
	}
	return b.String()
}

func metric(b *strings.Builder, value, label string) {
	fmt.Fprintf(b, `<div><div class="color-highlight size-h3">%s</div><div class="size-h6">%s</div></div>`, html.EscapeString(value), html.EscapeString(label))
}

func row(b *strings.Builder, label, value string) {
	fmt.Fprintf(b, `<div class="flex justify-between"><span class="color-paragraph">%s</span><span>%s</span></div>`, label, value)
}

func parsePercent(v string) (float64, error) {
	v = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(v), "%"))
	if v == "" {
		return 0, errors.New("empty percentage")
	}
	return strconv.ParseFloat(v, 64)
}

func pduString(p gosnmp.SnmpPDU) string {
	switch v := p.Value.(type) {
	case []byte:
		return strings.TrimSpace(string(v))
	case string:
		return strings.TrimSpace(v)
	case nil:
		return ""
	default:
		return strings.TrimSpace(fmt.Sprint(v))
	}
}

func pduUint64(p gosnmp.SnmpPDU) (uint64, error) {
	switch v := p.Value.(type) {
	case uint64:
		return v, nil
	case uint32:
		return uint64(v), nil
	case int:
		if v < 0 {
			return 0, errors.New("negative integer")
		}
		return uint64(v), nil
	default:
		n := gosnmp.ToBigInt(p.Value)
		if n == nil || n.Sign() < 0 {
			return 0, fmt.Errorf("not an unsigned integer: %v", p.Value)
		}
		return n.Uint64(), nil
	}
}

func pduInt(p gosnmp.SnmpPDU) (int, error) {
	n := gosnmp.ToBigInt(p.Value)
	if n == nil {
		return 0, fmt.Errorf("not an integer: %v", p.Value)
	}
	return int(n.Int64()), nil
}

func normalizeOID(v string) string {
	if strings.HasPrefix(v, ".") {
		return v
	}
	return "." + v
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envDuration(key string, fallback time.Duration) (time.Duration, error) {
	v := os.Getenv(key)
	if v == "" {
		return fallback, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", key, err)
	}
	if d <= 0 {
		return 0, fmt.Errorf("%s must be > 0", key)
	}
	return d, nil
}

func envUint16(key string, fallback uint16) (uint16, error) {
	v := os.Getenv(key)
	if v == "" {
		return fallback, nil
	}
	n, err := strconv.ParseUint(v, 10, 16)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", key, err)
	}
	return uint16(n), nil
}
