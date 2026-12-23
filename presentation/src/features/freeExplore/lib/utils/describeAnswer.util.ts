import { describeFailure, type Task, type TaskList } from '@entities/task';
import { formatDuration } from '@shared/lib';
import type { Exchange } from '@shared/types/api.types';
import type { ScenarioResult } from '@shared/ui/ScenarioPanel';

import type { OperationId } from '../../model/const/operations.const';

const titles: Record<OperationId, string> = {
  create: 'Created', list: 'Listed', open: 'Opened', change: 'Changed', delete: 'Deleted',
};

const describeData = (data: Task | TaskList | null) => {
  if (!data) return 'The action is gone. Its history stays.';
  if ('items' in data) return data.items.length === 1 ? '1 action found.' : `${data.items.length} actions found.`;
  return `“${data.title}” is at version ${data.version}.`;
};

export const describeAnswer = (operation: OperationId, exchange: Exchange<Task | TaskList>): ScenarioResult => {
  const { status, data, problem, durationMs } = exchange;
  const note = `HTTP ${status} in ${formatDuration(durationMs)}.`;
  if (status >= 200 && status < 300) {
    return { tone: 'ok', title: titles[operation], detail: describeData(data), note };
  }
  if (status === 0) return describeFailure(exchange);

  const fields = problem?.errors?.map(({ pointer, detail }) => `${pointer || 'body'} ${detail}`).join('; ');
  return { ...describeFailure(exchange), ...(fields && { detail: fields }), note };
};
