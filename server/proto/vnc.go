package proto

type VNCState string

const (
	VNCStopped VNCState = "stopped"
	VNCRunning VNCState = "running"
	VNCError   VNCState = "error"
)

type VNCConfigReq struct {
	Enabled  bool   `json:"enabled"`
	Address  string `json:"address"`
	Password string `json:"password"`
	Width    uint16 `json:"width"`
	Height   uint16 `json:"height"`
	Quality  uint16 `json:"quality"`
	FPS      int    `json:"fps"`
}

type VNCConfigRsp struct {
	Enabled     bool   `json:"enabled"`
	Address     string `json:"address"`
	HasPassword bool   `json:"hasPassword"`
	Width       uint16 `json:"width"`
	Height      uint16 `json:"height"`
	Quality     uint16 `json:"quality"`
	FPS         int    `json:"fps"`
}

type GetVNCStatusRsp struct {
	State       VNCState `json:"state"`
	Enabled     bool     `json:"enabled"`
	Running     bool     `json:"running"`
	Address     string   `json:"address"`
	HasPassword bool     `json:"hasPassword"`
	Width       uint16   `json:"width"`
	Height      uint16   `json:"height"`
	Quality     uint16   `json:"quality"`
	FPS         int      `json:"fps"`
	Error       string   `json:"error"`
}
