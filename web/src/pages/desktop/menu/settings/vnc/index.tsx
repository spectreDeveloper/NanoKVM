import { useEffect, useState } from 'react';
import type { ReactNode } from 'react';
import { Alert, Button, Divider, Input, InputNumber, Popconfirm, Switch, message } from 'antd';
import {
  LoaderCircleIcon,
  MonitorIcon,
  PlayIcon,
  RotateCwIcon,
  SquareIcon
} from 'lucide-react';

import * as api from '@/api/extensions/vnc.ts';
import type { VNCConfig, VNCStatus } from '@/api/extensions/vnc.ts';

const defaultConfig: VNCConfig = {
  enabled: false,
  address: '127.0.0.1:5900',
  password: '',
  width: 960,
  height: 540,
  quality: 50,
  fps: 8
};

type LoadingAction = '' | 'loading' | 'saving' | 'starting' | 'stopping' | 'restarting';

export const VNC = () => {
  const [config, setConfig] = useState<VNCConfig>(defaultConfig);
  const [status, setStatus] = useState<VNCStatus>();
  const [loading, setLoading] = useState<LoadingAction>('loading');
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
        setConfig({ ...defaultConfig, ...configRsp.data, password: '' });
      }
    } catch (err: any) {
      setErrMsg(err?.message || 'Failed to load VNC status');
    } finally {
      setLoading('');
    }
  }

  function update(field: keyof VNCConfig, value: string | number | boolean | undefined | null) {
    setConfig((current) => ({ ...current, [field]: value ?? '' }));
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

      message.success(restart ? 'VNC saved and restarted' : 'VNC saved');
      await refresh();
    } catch (err: any) {
      setErrMsg(err?.message || 'Failed to save VNC config');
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
      setErrMsg(err?.message || `Failed to ${action} VNC`);
    } finally {
      setLoading('');
    }
  }

  const isBusy = loading !== '';
  const isRunning = status?.state === 'running';
  const hasPassword = config.hasPassword || !!config.password;

  return (
    <div className="flex flex-col space-y-5">
      <div className="flex items-center justify-between">
        <div className="flex items-center space-x-2">
          <MonitorIcon size={18} className="text-sky-400" />
          <span className="text-base">VNC</span>
        </div>

        <div className="flex items-center space-x-2">
          <Button
            size="small"
            shape="circle"
            icon={<RotateCwIcon size={15} />}
            loading={loading === 'loading' || loading === 'restarting'}
            onClick={() => control('restart')}
            disabled={!hasPassword || isBusy}
          />

          {isRunning ? (
            <Popconfirm
              title="Stop VNC bridge?"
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
              disabled={!hasPassword || isBusy}
            />
          )}
        </div>
      </div>

      {loading === 'loading' ? (
        <div className="flex items-center justify-center space-x-2 py-8 text-neutral-500">
          <LoaderCircleIcon className="animate-spin" size={18} />
          <span>Loading VNC...</span>
        </div>
      ) : (
        <>
          <div className="rounded-lg bg-neutral-800/60 p-4">
            <div className="grid grid-cols-2 gap-3 text-sm">
              <StatusRow label="State" value={status?.state || 'stopped'} active={isRunning} />
              <StatusRow label="Address" value={status?.address || config.address} />
              <StatusRow label="Autostart" value={status?.enabled ? 'Yes' : 'No'} />
              <StatusRow label="Password" value={status?.hasPassword ? 'Set' : 'Missing'} />
              <StatusRow label="Capture" value={`${config.width}x${config.height}`} />
              <StatusRow label="FPS" value={`${config.fps}`} />
            </div>
          </div>

          <Alert
            type="warning"
            showIcon
            message="Experimental raw RFB bridge"
            description="Keep VNC bound to loopback or reachable only through WireGuard/SSH tunneling. VNC authentication is limited by the RFB protocol to an 8-byte password and should not be exposed directly to an untrusted LAN."
          />

          <Divider className="opacity-50" />

          <div className="flex flex-col space-y-4">
            <div className="flex items-center justify-between">
              <div className="flex flex-col space-y-1">
                <span className="text-sm text-neutral-300">Autostart VNC</span>
                <span className="text-xs text-neutral-500">Start the bridge when NanoKVM starts.</span>
              </div>
              <Switch
                checked={config.enabled}
                loading={isBusy}
                onChange={(value) => update('enabled', value)}
              />
            </div>

            <Field label="Listen address">
              <Input
                value={config.address}
                placeholder="127.0.0.1:5900"
                onChange={(e) => update('address', e.target.value)}
              />
            </Field>

            <Field label="Password">
              <Input.Password
                value={config.password}
                maxLength={8}
                placeholder={
                  config.hasPassword ? 'Stored; leave blank to keep current password' : '1-8 bytes required'
                }
                onChange={(e) => update('password', e.target.value)}
              />
            </Field>

            <div className="grid grid-cols-2 gap-4">
              <Field label="Width">
                <InputNumber
                  className="w-full"
                  min={320}
                  max={1920}
                  value={config.width}
                  onChange={(value) => update('width', value)}
                />
              </Field>
              <Field label="Height">
                <InputNumber
                  className="w-full"
                  min={240}
                  max={1080}
                  value={config.height}
                  onChange={(value) => update('height', value)}
                />
              </Field>
              <Field label="Quality">
                <InputNumber
                  className="w-full"
                  min={30}
                  max={100}
                  value={config.quality}
                  onChange={(value) => update('quality', value)}
                />
              </Field>
              <Field label="FPS">
                <InputNumber
                  className="w-full"
                  min={1}
                  max={30}
                  value={config.fps}
                  onChange={(value) => update('fps', value)}
                />
              </Field>
            </div>
          </div>

          <div className="flex justify-end space-x-2 pt-3">
            <Button loading={loading === 'saving'} disabled={isBusy} onClick={() => save(false)}>
              Save
            </Button>
            <Button
              type="primary"
              loading={loading === 'saving' || loading === 'restarting'}
              disabled={isBusy || !hasPassword}
              onClick={() => save(true)}
            >
              Save & Restart
            </Button>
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
