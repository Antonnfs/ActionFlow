import { createJourney, useJourneyRun } from '@entities/journey';
import {
  type CreateTaskBody,
  findFailedStop,
  getDueDate,
  selectWorkspaceId,
  type Task,
  useCreateTask,
  useDemoSessionStore,
} from '@entities/task';
import type { Exchange } from '@shared/types/api.types';
import { useState } from 'react';

import { changedCaptions, replayCaptions } from '../../model/const/captions.const';

export type AttemptKind = 'first' | 'retry' | 'changed';

export interface Attempt {
  kind: AttemptKind;
  exchange: Exchange<Task>;
}

const isReplay = ({ responseHeaders }: Exchange<Task>) => responseHeaders['idempotent-replayed'] === 'true';

export const useSafeRetryRun = () => {
  const workspaceId = useDemoSessionStore(selectWorkspaceId);
  const { mutateAsync: createTask } = useCreateTask();
  const { run, isPlaying } = useJourneyRun();
  // Own meeting and key, so the count on this slide starts at zero.
  const [meetingId] = useState(() => crypto.randomUUID());
  const [idempotencyKey] = useState(() => `demo-${crypto.randomUUID()}`);
  const [body] = useState<CreateTaskBody>(() => ({
    title: 'Send the pricing summary to the client',
    meeting_id: meetingId,
    source: 'ai',
    priority: 'high',
    due_at: getDueDate(7).toISOString(),
  }));
  const [attempts, setAttempts] = useState<Attempt[]>([]);

  const send = async (kind: AttemptKind) => {
    const answer = await run({
      send: () => createTask({
        workspaceId,
        idempotencyKey,
        body: kind === 'changed' ? { ...body, title: 'A different action' } : body,
      }),
      toLegs: (result) => {
        const failedAt = findFailedStop(result);
        if (result.status === 409) {
          return createJourney.rest({ failedAt, tables: ['keys'], tablesTone: 'fail', captions: changedCaptions });
        }
        if (isReplay(result)) {
          return createJourney.rest({ failedAt, tables: ['keys'], captions: replayCaptions });
        }
        // The service answers; losing that answer on the way back is staged.
        return createJourney.rest({ failedAt, tables: ['tasks', 'keys', 'events'], isAnswerLost: true });
      },
    });
    if (answer) setAttempts((previous) => [...previous, { kind, exchange: answer }]);
  };

  const isSaved = attempts.some(({ exchange }) => exchange.status === 201);

  return { send, isPlaying, attempts, isSaved, title: body.title, workspaceId, meetingId };
};
