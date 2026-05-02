# VNC Bridge

This fork adds an experimental VNC/RFB bridge for NanoKVM custom firmware builds.

The upstream application already has browser streaming through MJPEG, H.264/WebRTC, direct H.264, and HID events over WebSocket. No native VNC/RFB endpoint was present in the codebase when this bridge was added.

## UI

Open:

```text
Settings -> VNC
```

The page can:

- set the listen address
- set or rotate the VNC password
- choose capture width, height, JPEG quality, and FPS
- enable autostart
- start, stop, and restart the bridge
- show current runtime state

The default listen address is:

```text
127.0.0.1:5900
```

Use SSH forwarding or WireGuard to reach the service remotely:

```powershell
ssh -L 5900:127.0.0.1:5900 root@<nanokvm-ip>
```

Then connect the VNC client to:

```text
127.0.0.1:5900
```

## Configuration

Runtime configuration is stored at:

```text
/etc/kvm/vnc.json
```

The file is written with `0600` permissions. The API does not return the stored password; it only reports whether one exists.

Default capture parameters:

| Field | Default |
|---|---:|
| Width | 960 |
| Height | 540 |
| JPEG quality | 50 |
| FPS | 8 |

## Protocol Scope

Implemented:

- RFB 3.8 handshake
- classic VNC authentication
- 32-bit true-color raw framebuffer updates
- common keyboard keysyms
- absolute pointer movement, buttons, and basic wheel events

Not implemented:

- Tight, ZRLE, Hextile, or other compressed VNC encodings
- clipboard sync
- desktop resize negotiation
- encrypted VNC transport

## Security Notes

Do not expose this directly to an untrusted LAN.

Classic VNC authentication is kept for client compatibility, but it has protocol-level limits:

- passwords are limited to 8 bytes
- the VNC session itself is not encrypted
- raw framebuffer updates can consume significant bandwidth

Recommended deployment:

1. keep VNC bound to `127.0.0.1:5900`
2. connect through SSH forwarding or WireGuard
3. bind to `0.0.0.0:5900` only after firewall/VPN access rules are confirmed

The browser UI remains the preferred remote console for low-latency H.264/WebRTC use. The VNC bridge exists for compatibility with VNC workflows and automation tools.
