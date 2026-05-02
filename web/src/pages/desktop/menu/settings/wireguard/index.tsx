import { useEffect, useState } from 'react';
import type { ReactNode } from 'react';
import { Alert, Button, Divider, Input, InputNumber, Popconfirm, QRCode, Switch, message } from 'antd';
import {
  CopyIcon,
  DownloadIcon,
  KeyRoundIcon,
  LoaderCircleIcon,
  PlayIcon,
  QrCodeIcon,
  RotateCwIcon,
  ShieldCheckIcon,
  SquareIcon
} from 'lucide-react';

import * as api from '@/api/extensions/wireguard.ts';
import type { WireGuardConfig, WireGuardStatus } from '@/api/extensions/wireguard.ts';

const { TextArea } = Input;

const defaultConfig: WireGuardConfig = {
  address: '10.77.0.2/24',
  privateKey: '',
  peerPublicKey: '',
  peerPresharedKey: '',
  peerEndpoint: '',
  peerAllowedIPs: '10.77.0.0/24',
  persistentKeepalive: 25,
  mtu: 1280
};

type LoadingAction =
  | ''
  | 'loading'
  | 'saving'
  | 'generating'
  | 'exporting'
  | 'starting'
  | 'stopping'
  | 'restarting';

export const WireGuard = () => {
  const [config, setConfig] = useState<WireGuardConfig>(defaultConfig);
  const [status, setStatus] = useState<WireGuardStatus>();
  const [loading, setLoading] = useState<LoadingAction>('loading');
  const [exportedConfig, setExportedConfig] = useState('');
  const [errMsg, setErrMsg] = useState('');

  useEffect(() => {
    refresh();
  }, []);

  async function refresh() {
    setLoading('loading');
    setErrMsg('');

    try {
      const [statusRsp, configRsp] = await Promise.all([api.getStatus(), api.getConfig()]);

      if (statusRsp.code === 0) {
        setStatus(statusRsp.data);
      }
      if (configRsp.code === 0) {
        setConfig({ ...defaultConfig, ...configRsp.data, privateKey: '', peerPresharedKey: '' });
      }
      setExportedConfig('');
    } catch (err: any) {
      setErrMsg(err?.message || 'Failed to load WireGuard status');
    } finally {
      setLoading('');
    }
  }

  function update(field: keyof WireGuardConfig, value: string | number | undefined | null) {
    setConfig((current) => ({ ...current, [field]: value ?? '' }));
  }

  async function generateKey() {
    if (loading !== '') return;
    setLoading('generating');
    setErrMsg('');

    try {
      const rsp = await api.generateKey();
      if (rsp.code !== 0) {
        setErrMsg(rsp.msg);
        return;
      }

      setConfig((current) => ({
        ...current,
        privateKey: rsp.data.privateKey,
        publicKey: rsp.data.publicKey,
        privateKeySet: true
      }));
      message.success('WireGuard key generated');
    } catch (err: any) {
      setErrMsg(err?.message || 'Failed to generate key');
    } finally {
      setLoading('');
    }
  }

  async function save(restart = false) {
    if (loading !== '') return;
    setLoading('saving');
    setErrMsg('');

    try {
      const rsp = await api.saveConfig(config);
      if (rsp.code !== 0) {
        setErrMsg(rsp.msg);
        return;
      }

      if (restart) {
        const restartRsp = await api.restart();
        if (restartRsp.code !== 0) {
          setErrMsg(restartRsp.msg);
          return;
        }
      }

      message.success(restart ? 'WireGuard saved and restarted' : 'WireGuard saved');
      await refresh();
    } catch (err: any) {
      setErrMsg(err?.message || 'Failed to save WireGuard config');
    } finally {
      setLoading('');
    }
  }

  async function control(action: 'start' | 'stop' | 'restart') {
    if (loading !== '') return;
    setLoading(action === 'start' ? 'starting' : action === 'stop' ? 'stopping' : 'restarting');
    setErrMsg('');

    try {
      const rsp =
        action === 'start' ? await api.start() : action === 'stop' ? await api.stop() : await api.restart();
      if (rsp.code !== 0) {
        setErrMsg(rsp.msg);
        return;
      }
      await refresh();
    } catch (err: any) {
      setErrMsg(err?.message || `Failed to ${action} WireGuard`);
    } finally {
      setLoading('');
    }
  }

  function copy(value: string | undefined) {
    if (!value) return;
    navigator.clipboard.writeText(value).then(() => message.success('Copied'));
  }

  async function fetchExportConfig(): Promise<string> {
    const rsp = await api.exportConfig();
    if (rsp.code !== 0) {
      throw new Error(rsp.msg || 'Failed to export WireGuard config');
    }
    return rsp.data.config;
  }

  async function showExport() {
    if (loading !== '') return;
    setLoading('exporting');
    setErrMsg('');

    try {
      const content = await fetchExportConfig();
      setExportedConfig(content);
    } catch (err: any) {
      setErrMsg(err?.message || 'Failed to export WireGuard config');
    } finally {
      setLoading('');
    }
  }

  async function downloadConfig() {
    if (loading !== '') return;
    setLoading('exporting');
    setErrMsg('');

    try {
      const content = exportedConfig || (await fetchExportConfig());
      setExportedConfig(content);

      const blob = new Blob([content], { type: 'text/plain;charset=utf-8' });
      const url = URL.createObjectURL(blob);
      const link = document.createElement('a');
      link.href = url;
      link.download = 'nanokvm-wg0.conf';
      link.click();
      URL.revokeObjectURL(url);
    } catch (err: any) {
      setErrMsg(err?.message || 'Failed to download WireGuard config');
    } finally {
      setLoading('');
    }
  }

  const isBusy = loading !== '';
  const isRunning = status?.state === 'running';
  const isConfigured = status?.configured || config.privateKeySet;
  const canExport = !!status?.configured;

  return (
    <div className="flex flex-col space-y-5">
      <div className="flex items-center justify-between">
        <div className="flex items-center space-x-2">
          <ShieldCheckIcon size={18} className="text-blue-400" />
          <span className="text-base">WireGuard</span>
        </div>

        <div className="flex items-center space-x-2">
          <Button
            size="small"
            shape="circle"
            icon={<RotateCwIcon size={15} />}
            loading={loading === 'loading' || loading === 'restarting'}
            onClick={() => control('restart')}
            disabled={!isConfigured || isBusy}
          />

          {isRunning ? (
            <Popconfirm
              title="Stop WireGuard?"
              okText="Stop"
              cancelText="Cancel"
              onConfirm={() => control('stop')}
              disabled={isBusy}
            >
              <Button
                danger
                size="small"
                shape="circle"
                icon={<SquareIcon size={14} />}
                loading={loading === 'stopping'}
                disabled={isBusy}
              />
            </Popconfirm>
          ) : (
            <Button
              size="small"
              shape="circle"
              icon={<PlayIcon size={14} />}
              loading={loading === 'starting'}
              onClick={() => control('start')}
              disabled={!isConfigured || isBusy}
            />
          )}
        </div>
      </div>

      {loading === 'loading' ? (
        <div className="flex items-center justify-center space-x-2 py-8 text-neutral-500">
          <LoaderCircleIcon className="animate-spin" size={18} />
          <span>Loading WireGuard...</span>
        </div>
      ) : (
        <>
          <div className="rounded-lg bg-neutral-800/60 p-4">
            <div className="grid grid-cols-2 gap-3 text-sm">
              <StatusRow label="Installed" value={status?.installed ? 'Yes' : 'No'} />
              <StatusRow
                label="State"
                value={status?.state || 'unknown'}
                active={status?.state === 'running'}
              />
              <StatusRow label="Interface" value={status?.interface || 'wg0'} />
              <StatusRow label="Address" value={status?.address || config.address} />
              <StatusRow label="Peer" value={status?.peerEndpoint || config.peerEndpoint || '-'} />
              <StatusRow
                label="Handshake"
                value={formatHandshake(status?.latestHandshake)}
                active={!!status?.latestHandshake}
              />
              <StatusRow label="RX" value={formatBytes(status?.transferRx || 0)} />
              <StatusRow label="TX" value={formatBytes(status?.transferTx || 0)} />
            </div>
          </div>

          {status?.state === 'notInstall' && (
            <Alert
              type="error"
              showIcon
              message="WireGuard tools are not installed"
              description="This firmware needs wg, ip and kernel WireGuard support. The scpcom custom NanoKVM image should include them."
            />
          )}

          <Alert
            type="warning"
            showIcon
            message="Do not restrict LAN access until WireGuard is tested"
            description="Save, start WireGuard, connect from a VPN client, then harden firewall rules from the shell. This page intentionally avoids automatic lockout rules."
          />

          {canExport && (
            <div className="flex flex-col space-y-3">
              <div className="flex items-center justify-between">
                <span className="text-sm text-neutral-300">Export config</span>
                <div className="flex space-x-2">
                  <Popconfirm
                    title="Show WireGuard QR code?"
                    description="The QR code contains the private key from the stored wg0.conf."
                    okText="Show"
                    cancelText="Cancel"
                    onConfirm={showExport}
                    disabled={isBusy}
                  >
                    <Button
                      icon={<QrCodeIcon size={16} />}
                      loading={loading === 'exporting'}
                      disabled={isBusy}
                    >
                      QR
                    </Button>
                  </Popconfirm>
                  <Button
                    icon={<DownloadIcon size={16} />}
                    loading={loading === 'exporting'}
                    disabled={isBusy}
                    onClick={downloadConfig}
                  >
                    Download
                  </Button>
                </div>
              </div>

              {exportedConfig && (
                <div className="flex justify-center rounded bg-white p-3">
                  <QRCode value={exportedConfig} size={220} bordered={false} />
                </div>
              )}
            </div>
          )}

          <Divider className="opacity-50" />

          <div className="flex flex-col space-y-4">
            <Field label="Interface address">
              <Input
                value={config.address}
                placeholder="10.77.0.2/24"
                onChange={(e) => update('address', e.target.value)}
              />
            </Field>

            <Field label="Private key">
              <div className="flex space-x-2">
                <Input.Password
                  value={config.privateKey}
                  placeholder={
                    config.privateKeySet ? 'Stored; leave blank to keep current key' : 'Required'
                  }
                  onChange={(e) => update('privateKey', e.target.value)}
                />
                <Button
                  icon={<KeyRoundIcon size={16} />}
                  loading={loading === 'generating'}
                  onClick={generateKey}
                >
                  Generate
                </Button>
              </div>
            </Field>

            <Field label="Public key">
              <div className="flex space-x-2">
                <Input value={config.publicKey || status?.publicKey || ''} readOnly />
                <Button
                  icon={<CopyIcon size={16} />}
                  onClick={() => copy(config.publicKey || status?.publicKey)}
                />
              </div>
            </Field>

            <Field label="Peer public key">
              <Input
                value={config.peerPublicKey}
                placeholder="Server public key"
                onChange={(e) => update('peerPublicKey', e.target.value)}
              />
            </Field>

            <Field label="Peer preshared key">
              <Input.Password
                value={config.peerPresharedKey}
                placeholder={
                  config.peerPresharedKeySet ? 'Stored; leave blank to keep current key' : 'Optional'
                }
                onChange={(e) => update('peerPresharedKey', e.target.value)}
              />
            </Field>

            <Field label="Peer endpoint">
              <Input
                value={config.peerEndpoint}
                placeholder="vpn.example.com:51820"
                onChange={(e) => update('peerEndpoint', e.target.value)}
              />
            </Field>

            <Field label="Allowed IPs">
              <TextArea
                value={config.peerAllowedIPs}
                rows={2}
                placeholder="10.77.0.0/24"
                onChange={(e) => update('peerAllowedIPs', e.target.value)}
              />
            </Field>

            <div className="grid grid-cols-2 gap-4">
              <Field label="Persistent keepalive">
                <InputNumber
                  className="w-full"
                  min={0}
                  max={65535}
                  value={config.persistentKeepalive}
                  onChange={(value) => update('persistentKeepalive', value)}
                />
              </Field>

              <Field label="MTU">
                <InputNumber
                  className="w-full"
                  min={576}
                  max={1420}
                  value={config.mtu}
                  onChange={(value) => update('mtu', value)}
                />
              </Field>
            </div>
          </div>

          <div className="flex items-center justify-between pt-3">
            <div className="flex items-center space-x-2 text-sm text-neutral-400">
              <span>Running</span>
              <Switch checked={isRunning} disabled />
            </div>

            <div className="flex space-x-2">
              <Button loading={loading === 'saving'} disabled={isBusy} onClick={() => save(false)}>
                Save
              </Button>
              <Button
                type="primary"
                loading={loading === 'saving' || loading === 'restarting'}
                disabled={isBusy}
                onClick={() => save(true)}
              >
                Save & Restart
              </Button>
            </div>
          </div>

          {errMsg && <div className="text-sm text-red-500">{errMsg}</div>}
        </>
      )}
    </div>
  );
};

type FieldProps = {
  label: string;
  children: ReactNode;
};

const Field = ({ label, children }: FieldProps) => (
  <div className="flex flex-col space-y-1">
    <span className="text-sm text-neutral-300">{label}</span>
    {children}
  </div>
);

type StatusRowProps = {
  label: string;
  value: string;
  active?: boolean;
};

const StatusRow = ({ label, value, active = false }: StatusRowProps) => (
  <div className="flex min-w-0 justify-between gap-3">
    <span className="shrink-0 text-neutral-400">{label}</span>
    <span className={active ? 'truncate text-green-400' : 'truncate text-neutral-100'}>{value}</span>
  </div>
);

function formatBytes(value: number): string {
  if (!value) return '0 B';
  if (value < 1024) return `${value} B`;
  if (value < 1024 * 1024) return `${(value / 1024).toFixed(1)} KiB`;
  return `${(value / 1024 / 1024).toFixed(1)} MiB`;
}

function formatHandshake(value?: number): string {
  if (!value) return 'never';

  const seconds = Math.max(0, Math.floor(Date.now() / 1000 - value));
  if (seconds < 60) return `${seconds}s ago`;
  if (seconds < 3600) return `${Math.floor(seconds / 60)}m ago`;
  if (seconds < 86400) return `${Math.floor(seconds / 3600)}h ago`;
  return `${Math.floor(seconds / 86400)}d ago`;
}
