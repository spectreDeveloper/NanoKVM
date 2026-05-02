package proto

type WireGuardState string

const (
	WireGuardNotInstall    WireGuardState = "notInstall"
	WireGuardNotConfigured WireGuardState = "notConfigured"
	WireGuardStopped       WireGuardState = "stopped"
	WireGuardRunning       WireGuardState = "running"
	WireGuardError         WireGuardState = "error"
)

type WireGuardConfigReq struct {
	Address             string `json:"address"`
	PrivateKey          string `json:"privateKey"`
	PeerPublicKey       string `json:"peerPublicKey"`
	PeerPresharedKey    string `json:"peerPresharedKey"`
	PeerEndpoint        string `json:"peerEndpoint"`
	PeerAllowedIPs      string `json:"peerAllowedIPs"`
	PersistentKeepalive int    `json:"persistentKeepalive"`
	MTU                 int    `json:"mtu"`
}

type WireGuardConfigRsp struct {
	Address             string `json:"address"`
	PrivateKeySet       bool   `json:"privateKeySet"`
	PublicKey           string `json:"publicKey"`
	PeerPublicKey       string `json:"peerPublicKey"`
	PeerPresharedKeySet bool   `json:"peerPresharedKeySet"`
	PeerEndpoint        string `json:"peerEndpoint"`
	PeerAllowedIPs      string `json:"peerAllowedIPs"`
	PersistentKeepalive int    `json:"persistentKeepalive"`
	MTU                 int    `json:"mtu"`
}

type GetWireGuardStatusRsp struct {
	State           WireGuardState `json:"state"`
	Installed       bool           `json:"installed"`
	Configured      bool           `json:"configured"`
	Running         bool           `json:"running"`
	Interface       string         `json:"interface"`
	Address         string         `json:"address"`
	PublicKey       string         `json:"publicKey"`
	PeerPublicKey   string         `json:"peerPublicKey"`
	PeerEndpoint    string         `json:"peerEndpoint"`
	PeerAllowedIPs  string         `json:"peerAllowedIPs"`
	LatestHandshake int64          `json:"latestHandshake"`
	TransferRx      int64          `json:"transferRx"`
	TransferTx      int64          `json:"transferTx"`
	Error           string         `json:"error"`
}

type GenerateWireGuardKeyRsp struct {
	PrivateKey string `json:"privateKey"`
	PublicKey  string `json:"publicKey"`
}

type ExportWireGuardConfigRsp struct {
	Config string `json:"config"`
}
