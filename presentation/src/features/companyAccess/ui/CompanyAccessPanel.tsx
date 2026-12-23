import { selectReadingLevel, useDeckStore } from '@entities/deck';
import { describeFailure, getTaskSql } from '@entities/task';
import { classNames, formatDuration } from '@shared/lib';
import { Button } from '@shared/ui/Button';
import { ScenarioPanel, type ScenarioResult } from '@shared/ui/ScenarioPanel';

import { useCompanyAccessRun, type Visit } from '../lib/hooks/useCompanyAccessRun';
import { visitors } from '../model/const/visitors.const';
import cls from './CompanyAccessPanel.module.scss';

const outcomes: Record<number, { mark: string; text: string }> = {
  200: { mark: 'ok', text: 'Sees the action' },
  404: { mark: 'fail', text: 'Finds nothing' },
  401: { mark: 'fail', text: 'Stopped at the door' },
};

const describeVisit = ({ exchange }: Visit): ScenarioResult => {
  const note = `Answered in ${formatDuration(exchange.durationMs)}.`;
  if (exchange.status === 200) {
    return { tone: 'ok', title: 'Company A sees its action', detail: `“${exchange.data?.title}”`, note };
  }
  if (exchange.status === 404) {
    return { tone: 'fail', title: 'Company B finds nothing', detail: 'It asked for the exact ID and still got “not found”.', note };
  }
  if (exchange.status === 401) {
    return { tone: 'fail', title: 'Not let in', detail: 'Every request must say which company it is for.', note };
  }
  return describeFailure(exchange);
};

export const CompanyAccessPanel = ({ className }: { className?: string }) => {
  const isTechnical = useDeckStore(selectReadingLevel) === 'technical';
  const { visit, isPlaying, visits } = useCompanyAccessRun();
  const last = visits[0];

  return (
    <ScenarioPanel
      className={className}
      label="Open one action as different companies"
      isTechnical={isTechnical}
      isPlaying={isPlaying}
      calls={visits.map(({ visitor, exchange }) => ({
        label: visitors.find(({ id }) => id === visitor)?.button ?? visitor,
        exchange,
        sql: getTaskSql(exchange),
      }))}
      result={last ? describeVisit(last) : null}
      hint="Choose who opens the action. Real login is still to come: here, the caller just states its company."
      source={(
        <div className={cls.source}>
          <p className={cls.lead}>Who opens Company A’s action?</p>
          {visitors.map(({ id, name }) => {
            const status = visits.find(({ visitor }) => visitor === id)?.exchange.status;
            const outcome = status === undefined ? undefined : outcomes[status];
            return (
              <div key={id} className={cls.visitor}>
                <strong>{name}</strong>
                <span className={classNames(outcome && cls[outcome.mark])}>{outcome?.text ?? 'Not tried yet'}</span>
              </div>
            );
          })}
        </div>
      )}
      buttons={visitors.map(({ id, button }) => (
        <Button key={id} aria-label={`Open as: ${button}`} disabled={isPlaying} onClick={() => void visit(id)}>
          {button}
        </Button>
      ))}
    />
  );
};
