import { selectExplain, useJourneyStore } from '@entities/journey';
import { classNames } from '@shared/lib';
import { useState } from 'react';

import { type Gap, gaps } from '../model/const/gaps.const';
import cls from './ProductionGapsPanel.module.scss';

export const ProductionGapsPanel = ({ className }: { className?: string }) => {
  const explain = useJourneyStore(selectExplain);
  const [selected, setSelected] = useState<string | null>(null);

  const select = ({ name, node, caption }: Gap) => {
    setSelected(name);
    explain(node, caption, 'warn');
  };

  return (
    <section className={classNames(cls.panel, className)} aria-label="Still missing for production">
      {gaps.map((gap) => (
        <button
          key={gap.name}
          type="button"
          aria-pressed={selected === gap.name}
          className={cls.gap}
          onClick={() => select(gap)}
        >
          {gap.name}
        </button>
      ))}
    </section>
  );
};
