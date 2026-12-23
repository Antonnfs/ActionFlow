import { describeFailure, type Task } from '@entities/task';
import type { Exchange } from '@shared/types/api.types';
import type { ScenarioResult } from '@shared/ui/ScenarioPanel';

export const describeResult = (exchange: Exchange<Task>): ScenarioResult => {
  const { status, problem } = exchange;
  if (status === 201) {
    return { tone: 'ok', title: 'Saved', detail: 'The action is waiting for someone to start it.' };
  }
  if (status === 422 && problem?.errors?.some(({ pointer }) => pointer === '/meeting_id')) {
    return {
      tone: 'fail',
      title: 'Not accepted',
      detail: 'AI found this action but did not say in which meeting. Nothing was saved.',
    };
  }
  return describeFailure(exchange);
};
