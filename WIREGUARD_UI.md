# NanoKVM WireGuard UI Fork Notes

This fork adds a first-class WireGuard page under:

```text
Settings -> WireGuard
```

The goal is to replace the Tailscale workflow with a lighter, auditable WireGuard setup that runs on the NanoKVM custom Buildroot image.

## What Was Added

Backend:

```text
server/proto/wireguard.go
server/service/extensions/wireguard/service.go
server/router/extensions.go
```

Frontend:

```text
web/src/api/extensions/wireguard.ts
web/src/pages/desktop/menu/settings/wireguard/index.tsx
web/src/pages/desktop/menu/settings/index.tsx
web/src/i18n/locales/en.ts
```

## API

Authenticated endpoints under `/api/extensions`:

```text
GET  /wireguard/status
GET  /wireguard/config
POST /wireguard/config
GET  /wireguard/export
POST /wireguard/generate-key
POST /wireguard/start
POST /wireguard/stop
POST /wireguard/restart
```

`GET /wireguard/export` returns the full saved config for QR rendering and download. It is not called during normal page refresh. The UI fetches it only when the operator explicitly asks to show the QR code or download `nanokvm-wg0.conf`.

## Runtime Files

The backend writes:

```text
/etc/wireguard/wg0.conf
/etc/wireguard/wg0.env
/etc/init.d/S45wireguard
```

`wg0.conf` stores only native WireGuard data accepted by `wg setconf`.

`wg0.env` stores interface metadata that `wg setconf` does not understand:

```text
WG_ADDR='10.77.0.2/24'
WG_MTU=1280
```

The init script creates `wg0`, applies the address, runs `wg setconf`, and brings the interface up.

## Security Decisions

- User inputs are validated before writing config.
- WireGuard keys must match the expected base64 key shape.
- IP fields must parse as CIDR.
- Endpoint input rejects whitespace and shell metacharacters.
- Backend uses `exec.Command` with fixed arguments for runtime actions.
- Private key is never returned by `GET /wireguard/config`.
- Full config export is explicit because it contains the stored private key.
- If the private key field is left blank on save, the existing private key is kept.
- The page intentionally does not apply firewall lockout rules automatically.

Firewall hardening should be done only after confirming VPN access from another client.

## Expected Firmware Support

The `scpcom/LicheeSG-Nano-Build` NanoKVM image already has the needed base support in the `nanokvm-2025.02` Buildroot branch:

```text
BR2_PACKAGE_WIREGUARD_TOOLS=y
BR2_PACKAGE_NFTABLES=y
BR2_PACKAGE_IPTABLES=y
CONFIG_WIREGUARD=y
CONFIG_TUN=y
```

## Build Checks Run

Frontend:

```powershell
cd web
npm install
npm run build
```

Result: passed.

Backend targeted check:

```powershell
cd server
go test ./service/extensions/wireguard ./proto
```

Result: passed.

Full backend test/build on Windows currently fails in upstream code before reaching this feature because several packages depend on target-specific `common.GetKvmVision` support and NanoKVM native libraries.

## Deployment Shape

For a quick device test:

1. Build the web UI and deploy `web/dist` as the NanoKVM web folder.
2. Cross-build `server/NanoKVM-Server` for the target as usual.
3. Ensure the firmware contains `wg`, `ip`, and kernel WireGuard support.
4. Open `Settings -> WireGuard`.
5. Generate a key, paste the server peer data, save, and start.
6. Use the QR or Download controls only from a trusted browser session; exported configs include the private key.

Recommended topology:

```text
NanoKVM wg0 10.77.0.2 -> your WireGuard router/VPS 10.77.0.1
```

Do not expose the NanoKVM web UI directly to WAN.
