import { Tooltip } from 'antd';
import clsx from 'clsx';
import { useAtom } from 'jotai';
import { ActivityIcon } from 'lucide-react';
import { useTranslation } from 'react-i18next';

import { statsVisibleAtom } from '@/jotai/settings.ts';

export const Stats = () => {
  const { t } = useTranslation();
  const [visible, setVisible] = useAtom(statsVisibleAtom);

  return (
    <Tooltip title={t('stats.title')} placement="bottom" mouseEnterDelay={0.6}>
      <div
        className={clsx(
          'flex h-[30px] w-[30px] cursor-pointer items-center justify-center rounded hover:bg-neutral-700/80',
          visible && 'bg-neutral-700/80'
        )}
        onClick={() => setVisible((current) => !current)}
      >
        <ActivityIcon size={17} className={visible ? 'text-green-400' : 'text-neutral-300'} />
      </div>
    </Tooltip>
  );
};
