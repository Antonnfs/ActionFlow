import { selectReadingLevel, useDeckStore } from '@entities/deck';
import { describeFailure, getTaskSql } from '@entities/task';
import { classNames } from '@shared/lib';
import { Button } from '@shared/ui/Button';
import { ScenarioPanel, type ScenarioResult } from '@shared/ui/ScenarioPanel';

import { type Move, useStatusRun } from '../lib/hooks/useStatusRun';
import { statuses, statusNames } from '../model/const/statuses.const';
import cls from './StatusRulesPanel.module.scss';

const describeMove = ({ from, to, exchange }: Move): ScenarioResult => {
  if (exchange.status === 200) {
    return from === to
      ? { tone: 'ok', title: `Still “${statusNames[to]}”`, detail: 'Repeating the current status is allowed.' }
      : { tone: 'ok', title: `Now “${statusNames[to]}”`, detail: `Moved from “${statusNames[from]}”.` };
  }
  if (exchange.status === 409) {
    return {
      tone: 'fail',
      title: 'Move refused',
      detail: `“${statusNames[from]}” cannot become “${statusNames[to]}”. The action is unchanged.`,
    };
  }
  return describeFailure(exchange);
};

export const StatusRulesPanel = ({ className }: { className?: string }) => {
  const isTechnical = useDeckStore(selectReadingLevel) === 'technical';
  const { moveTo, startOver, isPlaying, status, move } = useStatusRun();
  const isClosed = status === 'completed' || status === 'cancelled';

  const statusButtons = statuses.map(({ id, name }) => (
    <button
      key={id}
      type="button"
      disabled={isPlaying}
      aria-current={id === status ? 'step' : undefined}
      aria-label={`Move to ${name}`}
      className={classNames(cls.status, id === status && cls.current)}
      onClick={() => void moveTo(id)}
    >
      {name}
    </button>
  ));

  return (
    <ScenarioPanel
      className={className}
      label="Change the status of an action"
      isTechnical={isTechnical}
      isPlaying={isPlaying}
      calls={move ? [{ label: 'Move', exchange: move.exchange, sql: getTaskSql(move.exchange) }] : []}
      result={move && describeMove(move)}
      hint="Select a status to move the action there. Arrows show the allowed moves; try one that has no arrow too."
      source={(
        <div className={cls.source}>
          <p className={cls.lead}>“Collect feedback on the onboarding flow”</p>
          <div className={cls.diagram}>
            <svg viewBox="0 0 460 230" aria-hidden="true">
              <defs>
                <marker id="status-arrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="5" markerHeight="5" orient="auto">
                  <path d="M0 0 L10 5 L0 10 Z" />
                </marker>
              </defs>
              <path d="M170 32 H286" markerEnd="url(#status-arrow)" />
              <path d="M85 66 V160" markerEnd="url(#status-arrow)" />
              <path d="M375 66 V160" markerEnd="url(#status-arrow)" />
              <path d="M150 66 L304 160" markerEnd="url(#status-arrow)" />
              <path d="M310 66 L156 160" markerEnd="url(#status-arrow)" />
            </svg>
            {statusButtons}
          </div>
        </div>
      )}
      buttons={isTechnical
        ? <div className={cls.row}>{statusButtons}</div>
        : (
            <Button theme={isClosed ? 'signal' : 'outline'} disabled={isPlaying} onClick={startOver}>
              Start with a new action
            </Button>
          )}
    />
  );
};
