import { http } from '@/lib/http.ts';

export type WireGuardState = 'notInstall' | 'notConfigured' | 'stopped' | 'running' | 'error';

export type WireGuardStatus = {
  state: WireGuardState;
  installed: boolean;
  configured: boolean;
  running: boolean;
  interface: string;
  address: string;
  publicKey: string;
  peerPublicKey: string;
  peerEndpoint: string;
  peerAllowedIPs: string;
  latestHandshake: number;
  transferRx: number;
  transferTx: number;
  error: string;
};

export type WireGuardConfig = {
  address: string;
  privateKey?: string;
  privateKeySet?: boolean;
  publicKey?: string;
  peerPublicKey: string;
  peerPresharedKey?: string;
  peerPresharedKeySet?: boolean;
  peerEndpoint: string;
  peerAllowedIPs: string;
  persistentKeepalive: number;
  mtu: number;
};

export type WireGuardExport = {
  config: string;
};

export function getStatus() {
  return http.get('/api/extensions/wireguard/status');
}

export function getConfig() {
  return http.get('/api/extensions/wireguard/config');
}

export function saveConfig(config: WireGuardConfig) {
  return http.post('/api/extensions/wireguard/config', config);
}

export function exportConfig() {
  return http.get('/api/extensions/wireguard/export');
}

export function generateKey() {
  return http.post('/api/extensions/wireguard/generate-key');
}

export function start() {
  return http.post('/api/extensions/wireguard/start');
}

export function stop() {
  return http.post('/api/extensions/wireguard/stop');
}

export function restart() {
  return http.post('/api/extensions/wireguard/restart');
}
