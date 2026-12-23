import { createJourney, useJourneyRun } from '@entities/journey';
import {
  findFailedStop,
  selectOtherWorkspaceId,
  selectWorkspaceId,
  type Task,
  useCreateTask,
  useDemoSessionStore,
  useFetchTask,
} from '@entities/task';
import type { Exchange } from '@shared/types/api.types';
import { useState } from 'react';

import { captions } from '../../model/const/captions.const';
import type { VisitorId } from '../../model/const/visitors.const';

export interface Visit {
  visitor: VisitorId;
  exchange: Exchange<Task>;
}

export const useCompanyAccessRun = () => {
  const workspaceId = useDemoSessionStore(selectWorkspaceId);
  const otherWorkspaceId = useDemoSessionStore(selectOtherWorkspaceId);
  const { mutateAsync: createTask } = useCreateTask();
  const fetchTask = useFetchTask();
  const { run, isPlaying } = useJourneyRun();
  // Company A's action, created with the first visit.
  const [taskId, setTaskId] = useState<string | null>(null);
  const [visits, setVisits] = useState<Visit[]>([]);

  const visit = async (visitor: VisitorId) => {
    const answer = await run({
      receiveCaption: captions[visitor].receive,
      send: async () => {
        let id = taskId;
        if (!id) {
          const created = await createTask({
            workspaceId,
            idempotencyKey: `demo-${crypto.randomUUID()}`,
            body: { title: 'Send the pricing summary to the client' },
          });
          if (!created.data) return created;
          id = created.data.id;
          setTaskId(id);
        }
        const identity = { owner: workspaceId, other: otherWorkspaceId, unknown: undefined }[visitor];
        return fetchTask({ workspaceId: identity, id });
      },
      toLegs: (result) => createJourney.rest({
        failedAt: findFailedStop(result),
        tables: ['tasks'],
        tablesTone: result.status === 200 ? 'ok' : 'fail',
        captions: captions[visitor],
      }),
    });
    if (answer) setVisits((previous) => [{ visitor, exchange: answer }, ...previous.filter((v) => v.visitor !== visitor)]);
  };

  return { visit, isPlaying, visits };
};
