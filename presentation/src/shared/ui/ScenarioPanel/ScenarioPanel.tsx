import { classNames } from '@shared/lib';
import { ExchangeView, type ShownCall } from '@shared/ui/ExchangeView';
import type { ReactNode } from 'react';

import cls from './ScenarioPanel.module.scss';

export interface ScenarioResult {
  tone: 'ok' | 'fail';
  title: string;
  detail: string;
  /** Smaller closing line: timing or a count. */
  note?: string;
}

interface ScenarioPanelProps {
  label: string;
  isTechnical: boolean;
  isPlaying: boolean;
  /** What people see in the plain view; engineers see the calls instead. */
  source: ReactNode;
  buttons: ReactNode;
  calls: ShownCall[];
  result: ScenarioResult | null;
  hint: string;
  className?: string;
}

/** Left side of every live slide: the situation, the buttons and the outcome. */
export const ScenarioPanel = (props: ScenarioPanelProps) => {
  const { label, isTechnical, isPlaying, source, buttons, calls, result, hint, className } = props;

  return (
    <section className={classNames(cls.panel, className)} aria-label={label}>
      <div className={classNames(cls.source, isTechnical && cls.technical)}>
        {isTechnical ? <ExchangeView calls={calls} /> : source}
      </div>

      <div className={cls.buttons}>{buttons}</div>

      <div className={cls.result} role="status">
        {isPlaying && <p className={cls.quiet}>The path is slowed down so you can follow it.</p>}
        {!isPlaying && !result && <p className={cls.quiet}>{hint}</p>}
        {!isPlaying && result && (
          <>
            <p className={classNames(cls.title, cls[result.tone])}>{result.title}</p>
            <p>{result.detail}</p>
            {result.note && <p className={cls.quiet}>{result.note}</p>}
          </>
        )}
      </div>
    </section>
  );
};
