package vm

import (
	"NanoKVM-Server/proto"
	"os"
	"os/exec"

	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"
)

const (
	MicrophoneBlockScript = "/etc/init.d/S20micblock"
	MicrophoneBlockFlag   = "/etc/kvm/microphone_blocked"
)

var microphoneCaptureTools = []string{
	"/usr/bin/arecord",
	"/bin/arecord",
	"/usr/bin/tinycap",
	"/bin/tinycap",
	"/usr/bin/ffmpeg",
	"/bin/ffmpeg",
}

func (s *Service) GetMicrophoneBlockState(c *gin.Context) {
	var rsp proto.Response

	rsp.OkRspWithData(c, &proto.GetMicrophoneBlockStateRsp{
		Blocked: isMicrophoneBlocked(),
		Tools:   existingMicrophoneTools(),
	})
}

func (s *Service) BlockMicrophone(c *gin.Context) {
	var rsp proto.Response

	if err := writeMicrophoneBlockScript(); err != nil {
		log.Errorf("failed to write microphone block script: %s", err)
		rsp.ErrRsp(c, -1, "failed to write microphone block script")
		return
	}

	if err := exec.Command("sh", MicrophoneBlockScript, "start").Run(); err != nil {
		log.Errorf("failed to block microphone: %s", err)
		rsp.ErrRsp(c, -2, "failed to block microphone")
		return
	}

	rsp.OkRsp(c)
	log.Debugf("microphone input blocked")
}

func (s *Service) UnblockMicrophone(c *gin.Context) {
	var rsp proto.Response

	if _, err := os.Stat(MicrophoneBlockScript); err == nil {
		_ = exec.Command("sh", MicrophoneBlockScript, "stop").Run()
	}

	_ = os.Remove(MicrophoneBlockScript)
	_ = os.Remove(MicrophoneBlockFlag)

	rsp.OkRsp(c)
	log.Debugf("microphone input block removed")
}

func isMicrophoneBlocked() bool {
	if _, err := os.Stat(MicrophoneBlockFlag); err == nil {
		return true
	}
	if _, err := os.Stat(MicrophoneBlockScript); err == nil {
		return true
	}
	return false
}

func existingMicrophoneTools() []string {
	tools := make([]string, 0, len(microphoneCaptureTools))
	for _, tool := range microphoneCaptureTools {
		if _, err := os.Lstat(tool); err == nil {
			tools = append(tools, tool)
		}
	}
	return tools
}

func writeMicrophoneBlockScript() error {
	if err := os.MkdirAll("/etc/kvm", 0o700); err != nil {
		return err
	}

	script := `#!/bin/sh

FLAG="/etc/kvm/microphone_blocked"
TOOLS="/usr/bin/arecord /bin/arecord /usr/bin/tinycap /bin/tinycap /usr/bin/ffmpeg /bin/ffmpeg"

mute_alsa() {
  command -v amixer >/dev/null 2>&1 || return 0

  amixer -q -Dhw:0 cset name='ADC Capture Volume' 0 >/dev/null 2>&1 || true
  amixer -q -Dhw:0 cset name='ADC Capture Switch' off >/dev/null 2>&1 || true
  amixer -q -Dhw:0 sset Capture nocap >/dev/null 2>&1 || true
  amixer -q -Dhw:0 sset Mic mute >/dev/null 2>&1 || true
}

kill_recorders() {
  pkill arecord >/dev/null 2>&1 || true
  pkill tinycap >/dev/null 2>&1 || true
}

disable_capture_tools() {
  for tool in $TOOLS; do
    [ -e "$tool" ] || continue
    [ -L "$tool" ] && continue
    chmod 000 "$tool" >/dev/null 2>&1 || true
  done
}

restore_capture_tools() {
  for tool in $TOOLS; do
    [ -e "$tool" ] || continue
    [ -L "$tool" ] && continue
    chmod 755 "$tool" >/dev/null 2>&1 || true
  done
}

case "$1" in
  start)
    kill_recorders
    mute_alsa
    disable_capture_tools
    touch "$FLAG"
    ;;
  stop)
    restore_capture_tools
    rm -f "$FLAG"
    ;;
  restart)
    "$0" stop
    "$0" start
    ;;
  *)
    echo "Usage: $0 {start|stop|restart}"
    exit 1
    ;;
esac
`

	if err := os.WriteFile(MicrophoneBlockScript, []byte(script), 0o755); err != nil {
		return err
	}

	return os.Chmod(MicrophoneBlockScript, 0o755)
}
