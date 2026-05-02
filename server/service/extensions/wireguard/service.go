package wireguard

import (
	"NanoKVM-Server/proto"
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"
)

const (
	InterfaceName = "wg0"
	ConfigDir     = "/etc/wireguard"
	ConfigPath    = "/etc/wireguard/wg0.conf"
	EnvPath       = "/etc/wireguard/wg0.env"
	ScriptPath    = "/etc/init.d/S45wireguard"
	DefaultMTU    = 1280
)

var (
	keyRe      = regexp.MustCompile(`^[A-Za-z0-9+/]{43}=$`)
	endpointRe = regexp.MustCompile(`^[A-Za-z0-9._:\-\[\]]+$`)
)

type Service struct{}

type wireGuardConfig struct {
	Address             string
	PrivateKey          string
	PeerPublicKey       string
	PeerPresharedKey    string
	PeerEndpoint        string
	PeerAllowedIPs      string
	PersistentKeepalive int
	MTU                 int
}

type wireGuardRuntime struct {
	PublicKey       string
	PeerPublicKey   string
	PeerEndpoint    string
	PeerAllowedIPs  string
	LatestHandshake int64
	TransferRx      int64
	TransferTx      int64
}

func NewService() *Service {
	return &Service{}
}

func (s *Service) GetStatus(c *gin.Context) {
	var rsp proto.Response

	data := proto.GetWireGuardStatusRsp{
		Interface: InterfaceName,
		Installed: isInstalled(),
	}

	cfg, cfgErr := readConfig()
	data.Configured = cfgErr == nil
	if cfgErr == nil {
		data.Address = cfg.Address
		data.PublicKey = publicKeyFromPrivate(cfg.PrivateKey)
		data.PeerPublicKey = cfg.PeerPublicKey
		data.PeerEndpoint = cfg.PeerEndpoint
		data.PeerAllowedIPs = cfg.PeerAllowedIPs
	}

	if !data.Installed {
		data.State = proto.WireGuardNotInstall
		rsp.OkRspWithData(c, &data)
		return
	}

	if !data.Configured {
		data.State = proto.WireGuardNotConfigured
		if cfgErr != nil && !errors.Is(cfgErr, os.ErrNotExist) {
			data.Error = cfgErr.Error()
		}
		rsp.OkRspWithData(c, &data)
		return
	}

	data.Running = isRunning()
	if !data.Running {
		data.State = proto.WireGuardStopped
		rsp.OkRspWithData(c, &data)
		return
	}

	runtime, err := runtimeStatus()
	if err != nil {
		data.State = proto.WireGuardError
		data.Error = err.Error()
		rsp.OkRspWithData(c, &data)
		return
	}

	data.State = proto.WireGuardRunning
	data.PublicKey = firstNonEmpty(runtime.PublicKey, data.PublicKey)
	data.PeerPublicKey = firstNonEmpty(runtime.PeerPublicKey, data.PeerPublicKey)
	data.PeerEndpoint = firstNonEmpty(runtime.PeerEndpoint, data.PeerEndpoint)
	data.PeerAllowedIPs = firstNonEmpty(runtime.PeerAllowedIPs, data.PeerAllowedIPs)
	data.LatestHandshake = runtime.LatestHandshake
	data.TransferRx = runtime.TransferRx
	data.TransferTx = runtime.TransferTx

	rsp.OkRspWithData(c, &data)
}

func (s *Service) GetConfig(c *gin.Context) {
	var rsp proto.Response

	cfg, err := readConfig()
	if err != nil {
		rsp.OkRspWithData(c, &proto.WireGuardConfigRsp{
			Address:             "10.77.0.2/24",
			PeerAllowedIPs:      "10.77.0.0/24",
			PersistentKeepalive: 25,
			MTU:                 DefaultMTU,
		})
		return
	}

	rsp.OkRspWithData(c, &proto.WireGuardConfigRsp{
		Address:             cfg.Address,
		PrivateKeySet:       cfg.PrivateKey != "",
		PublicKey:           publicKeyFromPrivate(cfg.PrivateKey),
		PeerPublicKey:       cfg.PeerPublicKey,
		PeerPresharedKeySet: cfg.PeerPresharedKey != "",
		PeerEndpoint:        cfg.PeerEndpoint,
		PeerAllowedIPs:      cfg.PeerAllowedIPs,
		PersistentKeepalive: cfg.PersistentKeepalive,
		MTU:                 cfg.MTU,
	})
}

func (s *Service) SaveConfig(c *gin.Context) {
	var rsp proto.Response
	var req proto.WireGuardConfigReq

	if err := c.ShouldBindJSON(&req); err != nil {
		rsp.ErrRsp(c, -1, "invalid request")
		return
	}

	cfg, err := normalizeConfig(&req)
	if err != nil {
		rsp.ErrRsp(c, -2, err.Error())
		return
	}

	if err := writeConfig(cfg); err != nil {
		log.Errorf("failed to write wireguard config: %s", err)
		rsp.ErrRsp(c, -3, "failed to write config")
		return
	}

	rsp.OkRsp(c)
}

func (s *Service) GenerateKey(c *gin.Context) {
	var rsp proto.Response

	privateKey, publicKey, err := generateKeyPair()
	if err != nil {
		log.Errorf("failed to generate wireguard key: %s", err)
		rsp.ErrRsp(c, -1, "failed to generate key")
		return
	}

	rsp.OkRspWithData(c, &proto.GenerateWireGuardKeyRsp{
		PrivateKey: privateKey,
		PublicKey:  publicKey,
	})
}

func (s *Service) ExportConfig(c *gin.Context) {
	var rsp proto.Response

	cfg, err := readConfig()
	if err != nil {
		rsp.ErrRsp(c, -1, "WireGuard is not configured")
		return
	}

	rsp.OkRspWithData(c, &proto.ExportWireGuardConfigRsp{
		Config: renderExportConfig(cfg),
	})
}

func (s *Service) Start(c *gin.Context) {
	var rsp proto.Response

	if err := ensureInitScript(); err != nil {
		log.Errorf("failed to install wireguard init script: %s", err)
		rsp.ErrRsp(c, -1, "failed to install init script")
		return
	}

	if err := exec.Command(ScriptPath, "start").Run(); err != nil {
		log.Errorf("failed to start wireguard: %s", err)
		rsp.ErrRsp(c, -2, "failed to start")
		return
	}

	rsp.OkRsp(c)
}

func (s *Service) Stop(c *gin.Context) {
	var rsp proto.Response

	if fileExists(ScriptPath) {
		_ = exec.Command("sh", ScriptPath, "stop").Run()
		_ = os.Chmod(ScriptPath, 0o644)
	} else {
		_ = exec.Command("ip", "link", "del", InterfaceName).Run()
	}

	rsp.OkRsp(c)
}

func (s *Service) Restart(c *gin.Context) {
	var rsp proto.Response

	if err := ensureInitScript(); err != nil {
		log.Errorf("failed to install wireguard init script: %s", err)
		rsp.ErrRsp(c, -1, "failed to install init script")
		return
	}

	if err := exec.Command(ScriptPath, "restart").Run(); err != nil {
		log.Errorf("failed to restart wireguard: %s", err)
		rsp.ErrRsp(c, -2, "failed to restart")
		return
	}

	rsp.OkRsp(c)
}

func normalizeConfig(req *proto.WireGuardConfigReq) (*wireGuardConfig, error) {
	existing, _ := readConfig()

	cfg := &wireGuardConfig{
		Address:             strings.TrimSpace(req.Address),
		PrivateKey:          strings.TrimSpace(req.PrivateKey),
		PeerPublicKey:       strings.TrimSpace(req.PeerPublicKey),
		PeerPresharedKey:    strings.TrimSpace(req.PeerPresharedKey),
		PeerEndpoint:        strings.TrimSpace(req.PeerEndpoint),
		PeerAllowedIPs:      normalizeCSV(req.PeerAllowedIPs),
		PersistentKeepalive: req.PersistentKeepalive,
		MTU:                 req.MTU,
	}

	if cfg.PrivateKey == "" && existing != nil {
		cfg.PrivateKey = existing.PrivateKey
	}

	if cfg.MTU == 0 {
		cfg.MTU = DefaultMTU
	}

	if cfg.PersistentKeepalive == 0 {
		cfg.PersistentKeepalive = 25
	}

	if err := validateCIDR(cfg.Address, "interface address"); err != nil {
		return nil, err
	}
	if err := validateKey(cfg.PrivateKey, "private key"); err != nil {
		return nil, err
	}
	if err := validateKey(cfg.PeerPublicKey, "peer public key"); err != nil {
		return nil, err
	}
	if cfg.PeerPresharedKey != "" {
		if err := validateKey(cfg.PeerPresharedKey, "peer preshared key"); err != nil {
			return nil, err
		}
	}
	if cfg.PeerEndpoint != "" && !endpointRe.MatchString(cfg.PeerEndpoint) {
		return nil, errors.New("invalid peer endpoint")
	}
	if err := validateCIDRList(cfg.PeerAllowedIPs, "peer allowed IPs"); err != nil {
		return nil, err
	}
	if cfg.PersistentKeepalive < 0 || cfg.PersistentKeepalive > 65535 {
		return nil, errors.New("persistent keepalive out of range")
	}
	if cfg.MTU < 576 || cfg.MTU > 1420 {
		return nil, errors.New("MTU must be between 576 and 1420")
	}

	return cfg, nil
}

func readConfig() (*wireGuardConfig, error) {
	if !fileExists(ConfigPath) || !fileExists(EnvPath) {
		return nil, os.ErrNotExist
	}

	cfg := &wireGuardConfig{MTU: DefaultMTU}

	env, err := os.ReadFile(EnvPath)
	if err != nil {
		return nil, err
	}
	for _, line := range strings.Split(string(env), "\n") {
		key, value, ok := parseEnvLine(line)
		if !ok {
			continue
		}
		switch key {
		case "WG_ADDR":
			cfg.Address = value
		case "WG_MTU":
			mtu, _ := strconv.Atoi(value)
			if mtu > 0 {
				cfg.MTU = mtu
			}
		}
	}

	file, err := os.Open(ConfigPath)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = file.Close()
	}()

	scanner := bufio.NewScanner(file)
	section := ""
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.Trim(line, "[]")
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		switch section {
		case "Interface":
			if key == "PrivateKey" {
				cfg.PrivateKey = value
			}
		case "Peer":
			switch key {
			case "PublicKey":
				cfg.PeerPublicKey = value
			case "PresharedKey":
				cfg.PeerPresharedKey = value
			case "Endpoint":
				cfg.PeerEndpoint = value
			case "AllowedIPs":
				cfg.PeerAllowedIPs = normalizeCSV(value)
			case "PersistentKeepalive":
				keepalive, _ := strconv.Atoi(value)
				cfg.PersistentKeepalive = keepalive
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}

	return cfg, nil
}

func writeConfig(cfg *wireGuardConfig) error {
	if err := os.MkdirAll(ConfigDir, 0o700); err != nil {
		return err
	}

	wgConf := renderWGConfig(cfg)
	env := renderEnv(cfg)

	if err := os.WriteFile(ConfigPath, []byte(wgConf), 0o600); err != nil {
		return err
	}
	if err := os.WriteFile(EnvPath, []byte(env), 0o600); err != nil {
		return err
	}
	return ensureInitScript()
}

func renderWGConfig(cfg *wireGuardConfig) string {
	lines := []string{
		"[Interface]",
		fmt.Sprintf("PrivateKey = %s", cfg.PrivateKey),
		"",
		"[Peer]",
		fmt.Sprintf("PublicKey = %s", cfg.PeerPublicKey),
	}
	if cfg.PeerPresharedKey != "" {
		lines = append(lines, fmt.Sprintf("PresharedKey = %s", cfg.PeerPresharedKey))
	}
	if cfg.PeerEndpoint != "" {
		lines = append(lines, fmt.Sprintf("Endpoint = %s", cfg.PeerEndpoint))
	}
	lines = append(lines, fmt.Sprintf("AllowedIPs = %s", cfg.PeerAllowedIPs))
	if cfg.PersistentKeepalive > 0 {
		lines = append(lines, fmt.Sprintf("PersistentKeepalive = %d", cfg.PersistentKeepalive))
	}
	return strings.Join(lines, "\n") + "\n"
}

func renderExportConfig(cfg *wireGuardConfig) string {
	lines := []string{
		"[Interface]",
		fmt.Sprintf("PrivateKey = %s", cfg.PrivateKey),
		fmt.Sprintf("Address = %s", cfg.Address),
		fmt.Sprintf("MTU = %d", cfg.MTU),
		"",
		"[Peer]",
		fmt.Sprintf("PublicKey = %s", cfg.PeerPublicKey),
	}
	if cfg.PeerPresharedKey != "" {
		lines = append(lines, fmt.Sprintf("PresharedKey = %s", cfg.PeerPresharedKey))
	}
	if cfg.PeerEndpoint != "" {
		lines = append(lines, fmt.Sprintf("Endpoint = %s", cfg.PeerEndpoint))
	}
	lines = append(lines, fmt.Sprintf("AllowedIPs = %s", cfg.PeerAllowedIPs))
	if cfg.PersistentKeepalive > 0 {
		lines = append(lines, fmt.Sprintf("PersistentKeepalive = %d", cfg.PersistentKeepalive))
	}
	return strings.Join(lines, "\n") + "\n"
}

func renderEnv(cfg *wireGuardConfig) string {
	return fmt.Sprintf("WG_ADDR=%s\nWG_MTU=%d\n", shellQuote(cfg.Address), cfg.MTU)
}

func ensureInitScript() error {
	script := `#!/bin/sh

WG_IF="wg0"
WG_CONF="/etc/wireguard/wg0.conf"
WG_ENV="/etc/wireguard/wg0.env"

[ -f "$WG_ENV" ] && . "$WG_ENV"
: "${WG_ADDR:=10.77.0.2/24}"
: "${WG_MTU:=1280}"

case "$1" in
  start)
    command -v wg >/dev/null 2>&1 || exit 1
    command -v ip >/dev/null 2>&1 || exit 1
    [ -f "$WG_CONF" ] || exit 1
    ip link show "$WG_IF" >/dev/null 2>&1 || ip link add "$WG_IF" type wireguard
    ip addr flush dev "$WG_IF" 2>/dev/null || true
    [ -n "$WG_ADDR" ] && ip addr add "$WG_ADDR" dev "$WG_IF"
    wg setconf "$WG_IF" "$WG_CONF"
    ip link set mtu "$WG_MTU" up dev "$WG_IF"
    ;;
  stop)
    ip link del "$WG_IF" 2>/dev/null || true
    ;;
  restart)
    "$0" stop
    sleep 1
    "$0" start
    ;;
  *)
    echo "Usage: $0 {start|stop|restart}"
    exit 1
    ;;
esac
`

	if err := os.WriteFile(ScriptPath, []byte(script), 0o755); err != nil {
		return err
	}
	return os.Chmod(ScriptPath, 0o755)
}

func generateKeyPair() (string, string, error) {
	privateKeyBytes, err := exec.Command("wg", "genkey").Output()
	if err != nil {
		return "", "", err
	}

	privateKey := strings.TrimSpace(string(privateKeyBytes))
	publicKey, err := publicKey(privateKey)
	if err != nil {
		return "", "", err
	}

	return privateKey, publicKey, nil
}

func publicKeyFromPrivate(privateKey string) string {
	key, err := publicKey(privateKey)
	if err != nil {
		return ""
	}
	return key
}

func publicKey(privateKey string) (string, error) {
	if privateKey == "" {
		return "", nil
	}
	cmd := exec.Command("wg", "pubkey")
	cmd.Stdin = strings.NewReader(privateKey + "\n")
	output, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(output)), nil
}

func runtimeStatus() (*wireGuardRuntime, error) {
	output, err := exec.Command("wg", "show", InterfaceName, "dump").Output()
	if err != nil {
		return nil, err
	}

	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	if len(lines) == 0 || lines[0] == "" {
		return nil, errors.New("empty wireguard status")
	}

	data := &wireGuardRuntime{}
	data.PublicKey, _ = commandOutput("wg", "show", InterfaceName, "public-key")
	if len(lines) > 1 {
		fields := strings.Fields(lines[1])
		if len(fields) >= 8 {
			data.PeerPublicKey = fields[0]
			data.PeerEndpoint = fields[2]
			data.PeerAllowedIPs = fields[3]
			data.LatestHandshake, _ = strconv.ParseInt(fields[4], 10, 64)
			data.TransferRx, _ = strconv.ParseInt(fields[5], 10, 64)
			data.TransferTx, _ = strconv.ParseInt(fields[6], 10, 64)
		}
	}

	return data, nil
}

func isInstalled() bool {
	if _, err := exec.LookPath("wg"); err != nil {
		return false
	}
	if _, err := exec.LookPath("ip"); err != nil {
		return false
	}
	return true
}

func isRunning() bool {
	return exec.Command("ip", "link", "show", InterfaceName).Run() == nil
}

func fileExists(path string) bool {
	_, err := os.Stat(filepath.Clean(path))
	return err == nil
}

func parseEnvLine(line string) (string, string, bool) {
	line = strings.TrimSpace(line)
	if line == "" || strings.HasPrefix(line, "#") {
		return "", "", false
	}
	key, value, ok := strings.Cut(line, "=")
	if !ok {
		return "", "", false
	}
	key = strings.TrimSpace(key)
	value = strings.TrimSpace(value)
	value = strings.Trim(value, `"`)
	value = strings.Trim(value, `'`)
	return key, value, true
}

func normalizeCSV(value string) string {
	parts := strings.Split(value, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return strings.Join(out, ", ")
}

func validateKey(value string, name string) error {
	if !keyRe.MatchString(value) {
		return fmt.Errorf("invalid %s", name)
	}
	return nil
}

func validateCIDR(value string, name string) error {
	if _, _, err := net.ParseCIDR(value); err != nil {
		return fmt.Errorf("invalid %s", name)
	}
	return nil
}

func validateCIDRList(value string, name string) error {
	if value == "" {
		return fmt.Errorf("invalid %s", name)
	}
	for _, part := range strings.Split(value, ",") {
		if err := validateCIDR(strings.TrimSpace(part), name); err != nil {
			return err
		}
	}
	return nil
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'"
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func commandOutput(name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	output, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("%w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return strings.TrimSpace(string(output)), nil
}
