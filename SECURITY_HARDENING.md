# Security Hardening Notes

This fork adds explicit controls for deployments that should avoid exposing KVM management features on an untrusted LAN.

## WireGuard

`Settings -> WireGuard` provides a native UI for custom firmware images that include `wg`, `ip`, and kernel WireGuard support.

The UI can:

- generate key pairs on the NanoKVM
- save `/etc/wireguard/wg0.conf` and `/etc/wireguard/wg0.env`
- install `/etc/init.d/S45wireguard`
- start, stop, and restart the `wg0` interface
- show runtime state, public key, latest handshake, RX/TX counters, peer endpoint, and allowed IPs

The stored private key is not returned through the API. The UI also avoids automatic firewall lockout rules. Confirm VPN access first, then apply any LAN restrictions from the shell or from a separate firewall policy.

The page can also show a QR code and download the saved `wg0.conf`. That path uses an explicit export endpoint because the returned config contains the private key. Use it only from a trusted browser session.

## Microphone Block

NanoKVM Cube/Lite hardware is based on the LicheeRV Nano module. Sipeed states in issue #693 that Cube/Lite inherit the module's onboard microphone and that recent firmware removed the microphone driver. A third-party teardown and test also showed that older images or custom images with ALSA capture tools could record audio through the onboard microphone.

This fork adds `Settings -> Device -> Microphone block` as defense-in-depth for custom images and lab images:

- writes `/etc/init.d/S20micblock`
- creates `/etc/kvm/microphone_blocked`
- stops common recorder processes such as `arecord` and `tinycap`
- mutes ALSA capture controls where `amixer` exposes them
- removes execute permissions from regular local capture binaries without following symlinks
- restores those execute permissions and removes the init script when unblocked

This is a software hardening control, not a physical hardware removal. A user with root access can reverse it, and custom kernels or added capture tools may need additional policy. For highest assurance, combine this with updated firmware, network isolation, strong account credentials, and physical removal if the deployment requires it.

References checked during implementation:

- Sipeed issue #693: https://github.com/sipeed/NanoKVM/issues/693
- Third-party microphone test: https://telefoncek.si/2025/02/2025-02-10-hidden-microphone-on-nanokvm/

## VNC Bridge

The upstream web stack exposes browser-focused MJPEG/H.264 streams and HID events, but no native VNC/RFB endpoint was present in the codebase when this feature was added.

This fork adds an experimental VNC bridge at `Settings -> VNC`:

- disabled by default
- default bind address `127.0.0.1:5900`
- VNC password required before start
- stores `/etc/kvm/vnc.json` with `0600` permissions
- supports RFB 3.8 VNC authentication
- sends raw framebuffer updates decoded from NanoKVM MJPEG capture
- maps VNC pointer and common keyboard events to NanoKVM HID reports

Operational guidance:

- Prefer leaving the bind address on loopback and reaching it with SSH forwarding or WireGuard.
- If binding to `0.0.0.0:5900`, do it only on a trusted VPN interface or behind firewall rules.
- Treat VNC auth as compatibility, not strong transport security. The classic VNC password is limited to 8 bytes by the protocol and the session is not encrypted.
- Keep the default resolution/FPS conservative. Raw VNC framebuffer updates use more bandwidth than the browser H.264/WebRTC mode.

## System Statistics Overlay

The menu bar includes a stats button that toggles a lightweight overlay. While enabled, the browser polls `/api/vm/stats` and shows:

- CPU usage
- memory usage
- load average
- uptime
- current stream FPS

Polling stops when the overlay is disabled.
