import { selectReadingLevel, useDeckStore } from '@entities/deck';
import { describeFailure, getTaskSql } from '@entities/task';
import { classNames } from '@shared/lib';
import { Button } from '@shared/ui/Button';
import { ScenarioPanel, type ScenarioResult } from '@shared/ui/ScenarioPanel';

import { type EditCall, useConcurrentEditRun } from '../lib/hooks/useConcurrentEditRun';
import { editors } from '../model/const/editors.const';
import cls from './ConcurrentEditPanel.module.scss';

const outcomeText = { saved: 'Saved', refused: 'Asked to reload' };

const describeResult = (race: EditCall[], retry: EditCall | null): ScenarioResult | null => {
  if (retry) {
    return retry.exchange.status === 200
      ? {
          tone: 'ok',
          title: 'Both changes are kept',
          detail: 'The action now has high priority and is in progress.',
          note: `Version ${retry.exchange.data?.version} after two accepted changes.`,
        }
      : describeFailure(retry.exchange);
  }
  if (race.length === 0) return null;

  const saved = race.find(({ exchange }) => exchange.status === 200);
  const refused = race.find(({ exchange }) => exchange.status === 412);
  if (!saved || !refused) return describeFailure(race.find(({ exchange }) => exchange.status !== 200)?.exchange ?? race[0].exchange);
  return {
    tone: 'ok',
    title: `${saved.editor.role} was first`,
    detail: `${refused.editor.role} is told to reload, so nobody’s change is silently overwritten.`,
    note: 'The order is real and can differ each time.',
  };
};

export const ConcurrentEditPanel = ({ className }: { className?: string }) => {
  const isTechnical = useDeckStore(selectReadingLevel) === 'technical';
  const {
    saveTogether, reloadAndRetry, isPlaying, race, retry, refused, getOutcome, canRetry,
  } = useConcurrentEditRun();
  const calls = [
    ...race.map(({ editor, exchange }) => ({ label: editor.role, exchange, sql: getTaskSql(exchange) })),
    ...(retry ? [{ label: 'Retry', exchange: retry.exchange, sql: getTaskSql(retry.exchange) }] : []),
  ];

  return (
    <ScenarioPanel
      className={className}
      label="Two people edit one action"
      isTechnical={isTechnical}
      isPlaying={isPlaying}
      calls={calls}
      result={describeResult(race, retry)}
      hint="Each click creates a fresh action and sends two real changes in parallel."
      source={(
        <div className={cls.source}>
          <p className={cls.lead}>Both opened “Prepare the design review”</p>
          {editors.map(({ id, role, change }) => {
            const outcome = isPlaying ? null : getOutcome(id);
            return (
              <div key={id} className={cls.editor}>
                <span className={cls.badge} aria-hidden="true">{id}</span>
                <p>
                  <strong>{role}</strong>
                  {change}
                </p>
                {outcome && <span className={classNames(cls.outcome, cls[outcome])}>{outcomeText[outcome]}</span>}
              </div>
            );
          })}
        </div>
      )}
      buttons={(
        <>
          <Button theme={canRetry ? 'outline' : 'signal'} disabled={isPlaying} onClick={() => void saveTogether()}>
            {race.length > 0 ? 'Race again' : 'Save both at once'}
          </Button>
          {canRetry && (
            <Button theme="signal" disabled={isPlaying} onClick={() => void reloadAndRetry()}>
              {refused?.editor.role} reloads
            </Button>
          )}
        </>
      )}
    />
  );
};
