import { selectReadingLevel, useDeckStore } from '@entities/deck';
import { formatDueDate, getDueDate, getTaskSql, useMeetingTasks } from '@entities/task';
import { formatDuration } from '@shared/lib';
import { Button } from '@shared/ui/Button';
import { ScenarioPanel } from '@shared/ui/ScenarioPanel';
import { useState } from 'react';

import { useCreateActionRun } from '../lib/hooks/useCreateActionRun';
import { describeResult } from '../lib/utils/describeResult.util';
import { agreedActions } from '../model/const/agreedActions.const';
import cls from './CreateActionPanel.module.scss';

const formatCount = (count: number) => (count === 1 ? '1 action' : `${count} actions`);

export const CreateActionPanel = ({ className }: { className?: string }) => {
  const isTechnical = useDeckStore(selectReadingLevel) === 'technical';
  const [selected, setSelected] = useState(0);
  const { send, isPlaying, exchange, workspaceId, meetingId } = useCreateActionRun();
  const { data: meetingTasks } = useMeetingTasks(workspaceId, meetingId);
  const savedCount = meetingTasks?.data?.items.length;

  const note = exchange && exchange.status > 0
    ? [
        `Answered in ${formatDuration(exchange.durationMs)}${isTechnical ? ` with HTTP ${exchange.status}` : ''}.`,
        savedCount !== undefined && `${formatCount(savedCount)} saved for this meeting.`,
      ].filter(Boolean).join(' ')
    : undefined;

  return (
    <ScenarioPanel
      className={className}
      label="Send an agreed action"
      isTechnical={isTechnical}
      isPlaying={isPlaying}
      calls={exchange ? [{ label: 'Create', exchange, sql: getTaskSql(exchange) }] : []}
      result={exchange && { ...describeResult(exchange), note }}
      hint="This presentation plays the AI notetaker. The service and its answers are real."
      source={(
        <fieldset className={cls.actions} disabled={isPlaying}>
          <legend>AI found these in the meeting</legend>
          {agreedActions.map((action, index) => (
            <label key={action.title} className={cls.action}>
              <input
                type="radio"
                name="agreed-action"
                checked={selected === index}
                onChange={() => setSelected(index)}
              />
              <span>
                <strong>{action.title}</strong>
                <small>Due {formatDueDate(getDueDate(action.dueInDays))}, {action.priority} priority</small>
              </span>
            </label>
          ))}
        </fieldset>
      )}
      buttons={(
        <>
          <Button theme="signal" disabled={isPlaying} onClick={() => void send(agreedActions[selected], true)}>
            Send to ActionFlow
          </Button>
          <Button disabled={isPlaying} onClick={() => void send(agreedActions[selected], false)}>
            Send without a meeting
          </Button>
        </>
      )}
    />
  );
};
