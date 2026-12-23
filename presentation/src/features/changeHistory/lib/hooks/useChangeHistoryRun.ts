import { type HistoryList, useFetchHistory } from '@entities/history';
import { createJourney, type Leg, useJourneyRun } from '@entities/journey';
import { useFetchMetrics } from '@entities/metrics';
import {
  findFailedStop,
  selectWorkspaceId,
  useCreateTask,
  useDeleteTask,
  useDemoSessionStore,
  useUpdateTask,
} from '@entities/task';
import type { Exchange } from '@shared/types/api.types';
import { useState } from 'react';

import { lifeCaptions, numbersCaption } from '../../model/const/captions.const';

export interface LifeRun {
  steps: { name: string; exchange: Exchange<unknown> }[];
  history: Exchange<HistoryList> | null;
}

type Shown = { kind: 'life'; life: LifeRun } | { kind: 'numbers'; numbers: Exchange<string> };

/** The step that failed unexpectedly, if any. The 409 is part of the story. */
export const findBrokenStep = ({ steps }: LifeRun) => steps
  .find(({ exchange: { status } }) => status !== 409 && (status < 200 || status >= 300))?.exchange;

const metricsLeg = (tone: Leg['tone'], travelMs: number): Leg => ({
  links: travelMs > 0 ? ['receive-metrics'] : [],
  reverse: true,
  stops: ['metrics'],
  tone,
  caption: numbersCaption,
  travelMs,
  holdMs: 400,
});

export const useChangeHistoryRun = () => {
  const workspaceId = useDemoSessionStore(selectWorkspaceId);
  const { mutateAsync: createTask } = useCreateTask();
  const { mutateAsync: updateTask } = useUpdateTask();
  const { mutateAsync: deleteTask } = useDeleteTask();
  const fetchHistory = useFetchHistory();
  const fetchMetrics = useFetchMetrics();
  const { run, isPlaying } = useJourneyRun();
  const [shown, setShown] = useState<Shown | null>(null);

  const liveThrough = async (): Promise<LifeRun> => {
    const created = await createTask({
      workspaceId,
      idempotencyKey: `demo-${crypto.randomUUID()}`,
      body: { title: 'Update the risk register' },
    });
    const steps: LifeRun['steps'] = [{ name: 'Create', exchange: created }];
    if (!created.data) return { steps, history: null };

    const { id } = created.data;
    const started = await updateTask({ workspaceId, id, version: 1, body: { status: 'in_progress' } });
    const refused = await updateTask({ workspaceId, id, version: 2, body: { status: 'pending' } });
    const finished = await updateTask({ workspaceId, id, version: 2, body: { status: 'completed' } });
    const deleted = await deleteTask({ workspaceId, id, version: 3 });
    steps.push(
      { name: 'Start', exchange: started },
      { name: 'Back', exchange: refused },
      { name: 'Finish', exchange: finished },
      { name: 'Delete', exchange: deleted },
    );
    return { steps, history: await fetchHistory(workspaceId, id) };
  };

  const showLife = async () => {
    const life = await run({
      send: liveThrough,
      toLegs: (answer) => {
        const broken = findBrokenStep(answer);
        return createJourney.rest({
          failedAt: broken ? findFailedStop(broken) ?? 'save' : null,
          tables: ['events', 'tasks'],
          captions: lifeCaptions,
        });
      },
    });
    if (life) setShown({ kind: 'life', life });
  };

  const showNumbers = async () => {
    const numbers = await run({
      firstLeg: metricsLeg('ok', 700),
      send: fetchMetrics,
      toLegs: ({ status }) => (status === 200 ? [] : [metricsLeg('fail', 0)]),
    });
    if (numbers) setShown({ kind: 'numbers', numbers });
  };

  return { showLife, showNumbers, isPlaying, shown };
};
