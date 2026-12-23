import { selectReadingLevel, useDeckStore } from '@entities/deck';
import { describeFailure, getTaskSql, type Task, useMeetingTasks } from '@entities/task';
import { classNames, formatDuration } from '@shared/lib';
import type { Exchange } from '@shared/types/api.types';
import { Button } from '@shared/ui/Button';
import { ScenarioPanel, type ScenarioResult } from '@shared/ui/ScenarioPanel';

import { type Attempt, useSafeRetryRun } from '../lib/hooks/useSafeRetryRun';
import cls from './SafeRetryPanel.module.scss';

const isReplay = ({ responseHeaders }: Exchange<Task>) => responseHeaders['idempotent-replayed'] === 'true';

const describeAttempt = ({ exchange }: Attempt) => {
  if (exchange.status === 409) return { mark: 'fail', text: 'Different action, same request: refused' };
  if (exchange.status !== 201) return { mark: 'fail', text: 'Not accepted' };
  return isReplay(exchange)
    ? { mark: 'ok', text: 'Sent again: same action returned' }
    : { mark: 'lost', text: 'Sent: the answer got lost' };
};

const describeResult = ({ exchange }: Attempt, savedCount?: number): ScenarioResult => {
  const count = savedCount === undefined ? '' : ` Saved for this meeting: ${savedCount}.`;
  if (exchange.status === 409) {
    return {
      tone: 'fail',
      title: 'Refused',
      detail: 'This request was already used for another action.',
      note: `Answered in ${formatDuration(exchange.durationMs)}.${count}`,
    };
  }
  if (exchange.status !== 201) return describeFailure(exchange);
  return isReplay(exchange)
    ? {
        tone: 'ok',
        title: 'Already saved, no duplicate',
        detail: 'The sender gets the original answer and can carry on.',
        note: `Answered in ${formatDuration(exchange.durationMs)}.${count}`,
      }
    : {
        tone: 'fail',
        title: 'No answer arrived',
        detail: 'The sender cannot tell whether the action was saved, so it has to try again.',
        note: 'The lost answer is staged. The saved action is real.',
      };
};

export const SafeRetryPanel = ({ className }: { className?: string }) => {
  const isTechnical = useDeckStore(selectReadingLevel) === 'technical';
  const { send, isPlaying, attempts, isSaved, title, workspaceId, meetingId } = useSafeRetryRun();
  const { data: meetingTasks } = useMeetingTasks(workspaceId, meetingId);
  const last = attempts.at(-1);

  return (
    <ScenarioPanel
      className={className}
      label="Send the same action twice"
      isTechnical={isTechnical}
      isPlaying={isPlaying}
      calls={attempts.slice(-3).reverse().map(({ exchange }, index) => ({
        label: `Send ${attempts.length - index}`,
        exchange,
        sql: getTaskSql(exchange),
      }))}
      result={last ? describeResult(last, meetingTasks?.data?.items.length) : null}
      hint="Send the action first. Its answer will get lost on the way back."
      source={(
        <div className={cls.source}>
          <p className={cls.action}>{title}</p>
          <ol className={cls.attempts}>
            {attempts.length === 0 && <li className={cls.empty}>{isPlaying ? 'On its way' : 'Not sent yet'}</li>}
            {attempts.slice(-4).map((attempt) => {
              const { mark, text } = describeAttempt(attempt);
              return <li key={attempts.indexOf(attempt)} className={classNames(cls.attempt, cls[mark])}>{text}</li>;
            })}
          </ol>
        </div>
      )}
      buttons={isSaved ? (
        <>
          <Button theme="signal" disabled={isPlaying} onClick={() => void send('retry')}>Send it again</Button>
          <Button disabled={isPlaying} onClick={() => void send('changed')}>Change it and resend</Button>
        </>
      ) : (
        <Button theme="signal" disabled={isPlaying} onClick={() => void send('first')}>Send to ActionFlow</Button>
      )}
    />
  );
};
