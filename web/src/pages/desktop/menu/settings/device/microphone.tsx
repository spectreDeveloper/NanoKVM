import { useEffect, useState } from 'react';
import { Popconfirm, Switch, Tooltip } from 'antd';
import { CircleAlertIcon, MicOffIcon } from 'lucide-react';
import { useTranslation } from 'react-i18next';

import * as api from '@/api/vm.ts';

export const Microphone = () => {
  const { t } = useTranslation();

  const [isBlocked, setIsBlocked] = useState(false);
  const [tools, setTools] = useState<string[]>([]);
  const [isLoading, setIsLoading] = useState(false);

  useEffect(() => {
    refresh();
  }, []);

  async function refresh() {
    setIsLoading(true);
    try {
      const rsp = await api.getMicrophoneBlockState();
      if (rsp.code === 0) {
        setIsBlocked(!!rsp.data?.blocked);
        setTools(rsp.data?.tools || []);
      }
    } finally {
      setIsLoading(false);
    }
  }

  async function update(block: boolean) {
    if (isLoading) return;
    setIsLoading(true);

    try {
      const rsp = block ? await api.blockMicrophone() : await api.unblockMicrophone();
      if (rsp.code !== 0) {
        console.log(rsp.msg);
        return;
      }
      setIsBlocked(block);
      await refresh();
    } finally {
      setIsLoading(false);
    }
  }

  return (
    <div className="flex items-center justify-between">
      <div className="flex flex-col space-y-1">
        <div className="flex items-center space-x-2">
          <MicOffIcon size={15} className={isBlocked ? 'text-green-500' : 'text-neutral-500'} />
          <span>{t('settings.device.microphone.title')}</span>

          <Tooltip
            title={t('settings.device.microphone.tip')}
            className="cursor-pointer"
            placement="right"
            styles={{ root: { maxWidth: '420px' } }}
          >
            <CircleAlertIcon className="text-neutral-500" size={14} />
          </Tooltip>
        </div>

        <span className="text-xs text-neutral-500">
          {isBlocked
            ? t('settings.device.microphone.blocked')
            : t('settings.device.microphone.description')}
        </span>

        {tools.length > 0 && (
          <span className="text-[11px] text-neutral-600">
            {t('settings.device.microphone.tools')}: {tools.join(', ')}
          </span>
        )}
      </div>

      {isBlocked ? (
        <Popconfirm
          title={t('settings.device.microphone.unblockConfirm')}
          okText={t('settings.device.okBtn')}
          cancelText={t('settings.device.cancelBtn')}
          placement="left"
          onConfirm={() => update(false)}
        >
          <Switch checked={true} loading={isLoading} />
        </Popconfirm>
      ) : (
        <Popconfirm
          title={t('settings.device.microphone.blockConfirm')}
          okText={t('settings.device.okBtn')}
          cancelText={t('settings.device.cancelBtn')}
          placement="left"
          onConfirm={() => update(true)}
        >
          <Switch checked={false} loading={isLoading} />
        </Popconfirm>
      )}
    </div>
  );
};
