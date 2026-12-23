import { createJourney, useJourneyRun } from '@entities/journey';
import {
  findFailedStop,
  getDueDate,
  selectMeetingId,
  selectWorkspaceId,
  type Task,
  useCreateTask,
  useDemoSessionStore,
} from '@entities/task';
import type { Exchange } from '@shared/types/api.types';
import { useState } from 'react';

import type { AgreedAction } from '../../model/const/agreedActions.const';

/** Sends one real request and plays its path; the answer is shown when the packet is back. */
export const useCreateActionRun = () => {
  const workspaceId = useDemoSessionStore(selectWorkspaceId);
  const meetingId = useDemoSessionStore(selectMeetingId);
  const { mutateAsync: createTask } = useCreateTask();
  const { run, isPlaying } = useJourneyRun();
  const [exchange, setExchange] = useState<Exchange<Task> | null>(null);

  const send = async (action: AgreedAction, hasMeeting: boolean) => {
    setExchange(null);
    const answer = await run({
      send: () => createTask({
        workspaceId,
        idempotencyKey: `demo-${crypto.randomUUID()}`,
        body: {
          title: action.title,
          ...(hasMeeting && { meeting_id: meetingId }),
          source: 'ai',
          priority: action.priority,
          due_at: getDueDate(action.dueInDays).toISOString(),
        },
      }),
      toLegs: (result) => createJourney.rest({
        failedAt: findFailedStop(result),
        tables: ['tasks', 'keys', 'events'],
      }),
    });
    if (answer) setExchange(answer);
  };

  return { send, isPlaying, exchange, workspaceId, meetingId };
};
