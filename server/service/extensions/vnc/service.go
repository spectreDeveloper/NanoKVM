package vnc

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"NanoKVM-Server/proto"

	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"
)

const (
	ConfigPath     = "/etc/kvm/vnc.json"
	DefaultAddress = "127.0.0.1:5900"
	DefaultWidth   = 960
	DefaultHeight  = 540
	DefaultQuality = 50
	DefaultFPS     = 8
)

var (
	manager       = newManager()
	autoStartOnce sync.Once
)

type Service struct{}

type config struct {
	Enabled  bool   `json:"enabled"`
	Address  string `json:"address"`
	Password string `json:"password"`
	Width    uint16 `json:"width"`
	Height   uint16 `json:"height"`
	Quality  uint16 `json:"quality"`
	FPS      int    `json:"fps"`
}

type serverManager struct {
	mu      sync.Mutex
	server  *rfbServer
	lastErr string
}

func NewService() *Service {
	autoStartOnce.Do(func() {
		go func() {
			if err := manager.AutoStart(); err != nil {
				log.Errorf("failed to autostart VNC bridge: %s", err)
			}
		}()
	})

	return &Service{}
}

func (s *Service) GetStatus(c *gin.Context) {
	var rsp proto.Response
	status := manager.Status()
	rsp.OkRspWithData(c, &status)
}

func (s *Service) GetConfig(c *gin.Context) {
	var rsp proto.Response

	cfg, err := readConfig()
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		rsp.ErrRsp(c, -1, "failed to read VNC config")
		return
	}

	rsp.OkRspWithData(c, configRsp(cfg))
}

func (s *Service) SaveConfig(c *gin.Context) {
	var rsp proto.Response
	var req proto.VNCConfigReq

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
		log.Errorf("failed to write VNC config: %s", err)
		rsp.ErrRsp(c, -3, "failed to write config")
		return
	}

	if cfg.Enabled {
		if err := manager.StartWithConfig(cfg); err != nil {
			log.Errorf("failed to start VNC bridge: %s", err)
			rsp.ErrRsp(c, -4, err.Error())
			return
		}
	} else {
		manager.Stop()
	}

	rsp.OkRsp(c)
}

func (s *Service) Start(c *gin.Context) {
	var rsp proto.Response

	cfg, err := readConfig()
	if err != nil {
		rsp.ErrRsp(c, -1, "VNC is not configured")
		return
	}
	cfg.Enabled = true

	if err := validateConfig(cfg); err != nil {
		rsp.ErrRsp(c, -2, err.Error())
		return
	}
	if err := writeConfig(cfg); err != nil {
		rsp.ErrRsp(c, -3, "failed to save VNC config")
		return
	}
	if err := manager.StartWithConfig(cfg); err != nil {
		log.Errorf("failed to start VNC bridge: %s", err)
		rsp.ErrRsp(c, -4, err.Error())
		return
	}

	rsp.OkRsp(c)
}

func (s *Service) Stop(c *gin.Context) {
	var rsp proto.Response

	if cfg, err := readConfig(); err == nil {
		cfg.Enabled = false
		_ = writeConfig(cfg)
	}
	manager.Stop()

	rsp.OkRsp(c)
}

func (s *Service) Restart(c *gin.Context) {
	var rsp proto.Response

	cfg, err := readConfig()
	if err != nil {
		rsp.ErrRsp(c, -1, "VNC is not configured")
		return
	}
	cfg.Enabled = true

	if err := validateConfig(cfg); err != nil {
		rsp.ErrRsp(c, -2, err.Error())
		return
	}
	if err := writeConfig(cfg); err != nil {
		rsp.ErrRsp(c, -3, "failed to save VNC config")
		return
	}
	if err := manager.StartWithConfig(cfg); err != nil {
		log.Errorf("failed to restart VNC bridge: %s", err)
		rsp.ErrRsp(c, -4, err.Error())
		return
	}

	rsp.OkRsp(c)
}

func newManager() *serverManager {
	return &serverManager{}
}

func (m *serverManager) AutoStart() error {
	cfg, err := readConfig()
	if err != nil {
		return nil
	}
	if !cfg.Enabled {
		return nil
	}
	return m.StartWithConfig(cfg)
}

func (m *serverManager) Status() proto.GetVNCStatusRsp {
	cfg, err := readConfig()
	if err != nil {
		cfg = defaultConfig()
	}

	m.mu.Lock()
	running := m.server != nil
	lastErr := m.lastErr
	m.mu.Unlock()

	state := proto.VNCStopped
	if running {
		state = proto.VNCRunning
	} else if lastErr != "" {
		state = proto.VNCError
	}

	return proto.GetVNCStatusRsp{
		State:       state,
		Enabled:     cfg.Enabled,
		Running:     running,
		Address:     cfg.Address,
		HasPassword: cfg.Password != "",
		Width:       cfg.Width,
		Height:      cfg.Height,
		Quality:     cfg.Quality,
		FPS:         cfg.FPS,
		Error:       lastErr,
	}
}

func (m *serverManager) StartWithConfig(cfg *config) error {
	if err := validateConfig(cfg); err != nil {
		return err
	}

	m.mu.Lock()
	old := m.server
	m.server = nil
	m.mu.Unlock()

	if old != nil {
		old.Stop()
	}

	srv := newRFBServer(*cfg)
	if err := srv.Start(); err != nil {
		m.mu.Lock()
		m.lastErr = err.Error()
		m.mu.Unlock()
		return err
	}

	m.mu.Lock()
	m.server = srv
	m.lastErr = ""
	m.mu.Unlock()

	return nil
}

func (m *serverManager) Stop() {
	m.mu.Lock()
	srv := m.server
	m.server = nil
	m.lastErr = ""
	m.mu.Unlock()

	if srv != nil {
		srv.Stop()
	}
}

func defaultConfig() *config {
	return &config{
		Address: DefaultAddress,
		Width:   DefaultWidth,
		Height:  DefaultHeight,
		Quality: DefaultQuality,
		FPS:     DefaultFPS,
	}
}

func configRsp(cfg *config) *proto.VNCConfigRsp {
	return &proto.VNCConfigRsp{
		Enabled:     cfg.Enabled,
		Address:     cfg.Address,
		HasPassword: cfg.Password != "",
		Width:       cfg.Width,
		Height:      cfg.Height,
		Quality:     cfg.Quality,
		FPS:         cfg.FPS,
	}
}

func normalizeConfig(req *proto.VNCConfigReq) (*config, error) {
	existing, _ := readConfig()

	cfg := defaultConfig()
	cfg.Enabled = req.Enabled
	cfg.Address = strings.TrimSpace(req.Address)
	cfg.Password = req.Password
	cfg.Width = req.Width
	cfg.Height = req.Height
	cfg.Quality = req.Quality
	cfg.FPS = req.FPS

	if existing != nil && cfg.Password == "" {
		cfg.Password = existing.Password
	}
	if cfg.Address == "" {
		cfg.Address = DefaultAddress
	}
	if cfg.Width == 0 {
		cfg.Width = DefaultWidth
	}
	if cfg.Height == 0 {
		cfg.Height = DefaultHeight
	}
	if cfg.Quality == 0 {
		cfg.Quality = DefaultQuality
	}
	if cfg.FPS == 0 {
		cfg.FPS = DefaultFPS
	}

	if err := validateConfig(cfg); err != nil {
		return nil, err
	}
	return cfg, nil
}

func validateConfig(cfg *config) error {
	if _, _, err := net.SplitHostPort(cfg.Address); err != nil {
		return fmt.Errorf("invalid listen address")
	}

	_, port, _ := net.SplitHostPort(cfg.Address)
	portNumber, err := strconv.Atoi(port)
	if err != nil || portNumber <= 0 || portNumber > 65535 {
		return fmt.Errorf("invalid listen port")
	}

	if cfg.Enabled && cfg.Password == "" {
		return fmt.Errorf("VNC password is required")
	}
	if len([]byte(cfg.Password)) > 8 {
		return fmt.Errorf("VNC password must be 8 bytes or less")
	}
	if cfg.Width < 320 || cfg.Width > 1920 {
		return fmt.Errorf("VNC width must be between 320 and 1920")
	}
	if cfg.Height < 240 || cfg.Height > 1080 {
		return fmt.Errorf("VNC height must be between 240 and 1080")
	}
	if cfg.Quality < 30 || cfg.Quality > 100 {
		return fmt.Errorf("VNC JPEG quality must be between 30 and 100")
	}
	if cfg.FPS < 1 || cfg.FPS > 30 {
		return fmt.Errorf("VNC FPS must be between 1 and 30")
	}

	return nil
}

func readConfig() (*config, error) {
	cfg := defaultConfig()

	raw, err := os.ReadFile(ConfigPath)
	if err != nil {
		return cfg, err
	}
	if err := json.Unmarshal(raw, cfg); err != nil {
		return nil, err
	}

	if cfg.Address == "" {
		cfg.Address = DefaultAddress
	}
	if cfg.Width == 0 {
		cfg.Width = DefaultWidth
	}
	if cfg.Height == 0 {
		cfg.Height = DefaultHeight
	}
	if cfg.Quality == 0 {
		cfg.Quality = DefaultQuality
	}
	if cfg.FPS == 0 {
		cfg.FPS = DefaultFPS
	}

	return cfg, nil
}

func writeConfig(cfg *config) error {
	if err := os.MkdirAll(filepath.Dir(ConfigPath), 0o700); err != nil {
		return err
	}

	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')

	return os.WriteFile(ConfigPath, raw, 0o600)
}
