import { useEffect, useState } from 'react';
import { useAtomValue } from 'jotai';

import * as api from '@/api/vm.ts';
import type { SystemStats } from '@/api/vm.ts';
import { statsVisibleAtom } from '@/jotai/settings.ts';

export const StatsOverlay = () => {
  const visible = useAtomValue(statsVisibleAtom);
  const [stats, setStats] = useState<SystemStats | null>(null);

  useEffect(() => {
    if (!visible) return;

    let cancelled = false;

    async function refresh() {
      try {
        const rsp = await api.getStats();
        if (!cancelled && rsp.code === 0) {
          setStats(rsp.data);
        }
      } catch {
        if (!cancelled) {
          setStats(null);
        }
      }
    }

    refresh();
    const timer = window.setInterval(refresh, 2000);

    return () => {
      cancelled = true;
      window.clearInterval(timer);
    };
  }, [visible]);

  if (!visible || !stats) return null;

  return (
    <div className="fixed right-4 top-14 z-[990] w-[240px] rounded bg-neutral-900/90 px-3 py-2 text-xs text-neutral-100 shadow-xl outline outline-1 outline-neutral-700 backdrop-blur">
      <div className="grid grid-cols-2 gap-x-4 gap-y-1">
        <Metric label="CPU" value={`${stats.cpuPercent.toFixed(1)}%`} />
        <Metric label="FPS" value={`${stats.fps}`} />
        <Metric label="Memory" value={`${stats.memoryPercent.toFixed(1)}%`} />
        <Metric label="Used" value={formatBytes(stats.memoryUsed)} />
        <Metric label="Load" value={stats.load1.toFixed(2)} />
        <Metric label="Uptime" value={formatUptime(stats.uptimeSeconds)} />
      </div>
    </div>
  );
};

type MetricProps = {
  label: string;
  value: string;
};

const Metric = ({ label, value }: MetricProps) => (
  <>
    <span className="text-neutral-400">{label}</span>
    <span className="truncate text-right tabular-nums">{value}</span>
  </>
);

function formatBytes(value: number): string {
  if (!value) return '0 B';
  if (value < 1024) return `${value} B`;
  if (value < 1024 * 1024) return `${(value / 1024).toFixed(1)} KiB`;
  if (value < 1024 * 1024 * 1024) return `${(value / 1024 / 1024).toFixed(1)} MiB`;
  return `${(value / 1024 / 1024 / 1024).toFixed(1)} GiB`;
}

function formatUptime(seconds: number): string {
  const days = Math.floor(seconds / 86400);
  const hours = Math.floor((seconds % 86400) / 3600);
  const minutes = Math.floor((seconds % 3600) / 60);

  if (days > 0) return `${days}d ${hours}h`;
  if (hours > 0) return `${hours}h ${minutes}m`;
  return `${minutes}m`;
}
