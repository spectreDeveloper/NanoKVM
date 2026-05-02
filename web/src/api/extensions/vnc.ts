import { http } from '@/lib/http.ts';

export type VNCState = 'stopped' | 'running' | 'error';

export type VNCStatus = {
  state: VNCState;
  enabled: boolean;
  running: boolean;
  address: string;
  hasPassword: boolean;
  width: number;
  height: number;
  quality: number;
  fps: number;
  error: string;
};

export type VNCConfig = {
  enabled: boolean;
  address: string;
  password?: string;
  hasPassword?: boolean;
  width: number;
  height: number;
  quality: number;
  fps: number;
};

export function getStatus() {
  return http.get('/api/extensions/vnc/status');
}

export function getConfig() {
  return http.get('/api/extensions/vnc/config');
}

export function saveConfig(config: VNCConfig) {
  return http.post('/api/extensions/vnc/config', config);
}

export function start() {
  return http.post('/api/extensions/vnc/start');
}

export function stop() {
  return http.post('/api/extensions/vnc/stop');
}

export function restart() {
  return http.post('/api/extensions/vnc/restart');
}
