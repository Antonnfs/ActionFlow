import { selectReadingLevel, useDeckStore } from '@entities/deck';
import { type HistoryEvent, historySql } from '@entities/history';
import { keepServiceLines, parseMetrics } from '@entities/metrics';
import { describeFailure, getTaskSql } from '@entities/task';
import { formatDuration } from '@shared/lib';
import { Button } from '@shared/ui/Button';
import type { ShownCall } from '@shared/ui/ExchangeView';
import { ScenarioPanel, type ScenarioResult } from '@shared/ui/ScenarioPanel';

import { findBrokenStep, useChangeHistoryRun } from '../lib/hooks/useChangeHistoryRun';
import cls from './ChangeHistoryPanel.module.scss';

const eventNames = { TaskCreated: 'Created', TaskUpdated: 'Changed', TaskDeleted: 'Deleted' };

const readerDown: ScenarioResult = {
  tone: 'fail',
  title: 'The demo reader did not answer',
  detail: 'Run “./scripts/present.sh” again. The changes themselves were saved.',
};

type Shown = NonNullable<ReturnType<typeof useChangeHistoryRun>['shown']>;

const describe = (shown: Shown): ScenarioResult => {
  if (shown.kind === 'numbers') {
    return shown.numbers.data
      ? { tone: 'ok', title: 'The service watches itself', detail: 'All traffic since it was started, not only yours.' }
      : { ...describeFailure(shown.numbers), title: 'No numbers arrived' };
  }
  const broken = findBrokenStep(shown.life);
  if (broken) return describeFailure(broken);
  const count = shown.life.history?.data?.items.length;
  if (count === undefined) return readerDown;
  return {
    tone: 'ok',
    title: `${count} changes recorded`,
    detail: 'The action is deleted, but its history is still there.',
    note: 'One change was refused, so it is not in the list.',
  };
};

const getCalls = (shown: Shown | null): ShownCall[] => {
  if (!shown) return [];
  if (shown.kind === 'numbers') {
    const { numbers } = shown;
    return [{
      label: 'Metrics',
      exchange: { ...numbers, data: numbers.data && keepServiceLines(numbers.data) },
      sql: 'No SQL: the counters live in the memory of the service and restart with it.',
    }];
  }
  const { history, steps } = shown.life;
  return [
    ...(history ? [{ label: 'History', exchange: history, sql: historySql }] : []),
    ...steps.map(({ name, exchange }) => ({ label: name, exchange, sql: getTaskSql(exchange) })),
  ];
};

const Timeline = ({ events }: { events: HistoryEvent[] }) => (
  <ol className={cls.timeline}>
    {events.map(({ event_id: id, event_type: type, version, fields }) => (
      <li key={id}>
        <strong>{eventNames[type]}</strong>
        <span>{fields.length > 0 ? `${fields.join(', ')}, version ${version}` : `version ${version}`}</span>
      </li>
    ))}
  </ol>
);

const Numbers = ({ text }: { text: string }) => {
  const { requests, averageMs, conflicts, replays } = parseMetrics(text);
  const rows = [
    ['Requests handled', requests],
    ['Average answer time', averageMs < 1 ? 'under 1 ms' : formatDuration(averageMs)],
    ['Conflicts refused', conflicts],
    ['Duplicates prevented', replays],
  ];
  return (
    <dl className={cls.numbers}>
      {rows.map(([name, value]) => (
        <div key={name}>
          <dt>{name}</dt>
          <dd>{value}</dd>
        </div>
      ))}
    </dl>
  );
};

export const ChangeHistoryPanel = ({ className }: { className?: string }) => {
  const isTechnical = useDeckStore(selectReadingLevel) === 'technical';
  const { showLife, showNumbers, isPlaying, shown } = useChangeHistoryRun();
  const events = shown?.kind === 'life' ? shown.life.history?.data?.items : undefined;
  const numbers = shown?.kind === 'numbers' ? shown.numbers.data : undefined;

  return (
    <ScenarioPanel
      className={className}
      label="History and numbers"
      isTechnical={isTechnical}
      isPlaying={isPlaying}
      calls={getCalls(shown)}
      result={shown && describe(shown)}
      hint="The first button sends five real requests: create, start, move back, finish and delete."
      source={(
        <div className={cls.source}>
          <p className={cls.lead}>{numbers ? 'Since the service was started' : '“Update the risk register”'}</p>
          {events && <Timeline events={events} />}
          {numbers && <Numbers text={numbers} />}
          {!events && !numbers && <p className={cls.empty}>Nothing recorded yet</p>}
        </div>
      )}
      buttons={(
        <>
          <Button theme="signal" disabled={isPlaying} onClick={() => void showLife()}>Run its whole life</Button>
          <Button disabled={isPlaying} onClick={() => void showNumbers()}>Show the numbers</Button>
        </>
      )}
    />
  );
};
