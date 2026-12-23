import { createJourney, useJourneyRun } from '@entities/journey';
import {
  findFailedStop,
  selectWorkspaceId,
  type Task,
  type TaskList,
  useDemoSessionStore,
  useLatestTasks,
  useSendRawTask,
} from '@entities/task';
import type { Exchange } from '@shared/types/api.types';
import { useState } from 'react';

import { type OperationId, operations } from '../../model/const/operations.const';

interface Answer {
  operation: OperationId;
  exchange: Exchange<Task | TaskList>;
}

export const useFreeExploreRun = () => {
  const workspaceId = useDemoSessionStore(selectWorkspaceId);
  const { data: latest } = useLatestTasks(workspaceId);
  const { mutateAsync: sendRaw } = useSendRawTask();
  const { run, isPlaying } = useJourneyRun();
  const [operationId, setOperationId] = useState<OperationId>('create');
  const [bodies, setBodies] = useState<Partial<Record<OperationId, string>>>({});
  const [selectedId, setSelectedId] = useState<string | null>(null);
  /** Typed by hand; otherwise the current version is used. */
  const [typedVersion, setTypedVersion] = useState<string | null>(null);
  const [answer, setAnswer] = useState<Answer | null>(null);

  const operation = operations.find(({ id }) => id === operationId) ?? operations[0];
  const tasks = latest?.data?.items ?? [];
  const task = tasks.find(({ id }) => id === selectedId) ?? tasks[0];
  const body = bodies[operationId] ?? operation.defaultBody;
  const version = typedVersion ?? String(task?.version ?? '');

  const send = async () => {
    const exchange = await run({
      send: () => sendRaw({
        workspaceId,
        method: operation.method,
        id: operation.needsTask ? task?.id : undefined,
        ifMatch: operation.needsVersion && version ? `"${version}"` : undefined,
        rawBody: body,
      }),
      toLegs: (result) => createJourney.rest({
        failedAt: findFailedStop(result),
        tables: operation.tables,
        tablesTone: result.status === 404 ? 'fail' : 'ok',
        captions: operation.captions,
      }),
    });
    if (!exchange) return;
    setTypedVersion(null);
    setAnswer({ operation: operation.id, exchange });
  };

  return {
    operation,
    selectOperation: (id: OperationId) => {
      setOperationId(id);
      setTypedVersion(null);
    },
    tasks,
    task,
    selectTask: (id: string) => {
      setSelectedId(id);
      setTypedVersion(null);
    },
    body,
    changeBody: (value: string) => setBodies((previous) => ({ ...previous, [operationId]: value })),
    version,
    changeVersion: setTypedVersion,
    canSend: !operation.needsTask || Boolean(task),
    send,
    isPlaying,
    answer,
  };
};
