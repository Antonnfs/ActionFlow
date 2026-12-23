import { createJourney, useJourneyRun } from '@entities/journey';
import {
  findFailedStop,
  selectWorkspaceId,
  type Task,
  type TaskStatus,
  useCreateTask,
  useDemoSessionStore,
  useUpdateTask,
} from '@entities/task';
import type { Exchange } from '@shared/types/api.types';
import { useState } from 'react';

import { allowedCaptions, receiveCaption, refusedCaptions } from '../../model/const/captions.const';

export interface Move {
  from: TaskStatus;
  to: TaskStatus;
  exchange: Exchange<Task>;
}

export const useStatusRun = () => {
  const workspaceId = useDemoSessionStore(selectWorkspaceId);
  const { mutateAsync: createTask } = useCreateTask();
  const { mutateAsync: updateTask } = useUpdateTask();
  const { run, isPlaying } = useJourneyRun();
  // Created with the first move, so opening the slide sends nothing.
  const [task, setTask] = useState<Task | null>(null);
  const [move, setMove] = useState<Move | null>(null);
  const status: TaskStatus = task?.status ?? 'pending';

  const moveTo = async (to: TaskStatus) => {
    setMove(null);
    const answer = await run({
      receiveCaption,
      send: async () => {
        const created = task ? null : await createTask({
          workspaceId,
          idempotencyKey: `demo-${crypto.randomUUID()}`,
          body: { title: 'Collect feedback on the onboarding flow' },
        });
        const current = task ?? created?.data;
        if (!current) return created!;

        const exchange = await updateTask({
          workspaceId, id: current.id, version: current.version, body: { status: to },
        });
        // Kept even if the slide moves on: the next move needs the real version.
        setTask(exchange.data ?? current);
        return exchange;
      },
      toLegs: (result) => createJourney.rest({
        failedAt: findFailedStop(result),
        tables: ['tasks', 'events'],
        captions: result.status === 409 ? refusedCaptions : allowedCaptions,
      }),
    });
    if (answer) setMove({ from: status, to, exchange: answer });
  };

  const startOver = () => {
    setTask(null);
    setMove(null);
  };

  return { moveTo, startOver, isPlaying, status, move };
};
