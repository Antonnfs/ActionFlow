import { createJourney, type Leg, useJourneyRun } from '@entities/journey';
import {
  findFailedStop,
  selectWorkspaceId,
  type Task,
  useCreateTask,
  useDemoSessionStore,
  useFetchTask,
  useUpdateTask,
} from '@entities/task';
import type { Exchange } from '@shared/types/api.types';
import { useState } from 'react';

import { raceCaptions, retryCaptions } from '../../model/const/captions.const';
import { type Editor, type EditorId, editors } from '../../model/const/editors.const';

export interface EditCall {
  editor: Editor;
  exchange: Exchange<Task>;
}

const findSaved = (calls: EditCall[]) => calls.find(({ exchange }) => exchange.status === 200);

/** Both packets travel together; the real answers decide which one goes on. */
const createRaceLegs = (calls: EditCall[]): Leg[] => {
  const winner = findSaved(calls)?.editor.id;
  const pending = editors.map(({ id }) => ({ label: id, tone: 'signal' as const }));
  const settled = editors.map(({ id }) => ({ label: id, tone: id === winner ? 'ok' as const : 'fail' as const }));

  return [
    { links: ['receive-check'], lanes: pending, stops: ['check'], caption: raceCaptions.check, travelMs: 600, holdMs: 1800 },
    { links: ['check-save'], lanes: pending, stops: ['save'], caption: raceCaptions.save, travelMs: 600, holdMs: 2600 },
    {
      links: ['save-tasks', 'save-events'],
      lanes: settled.filter(({ tone }) => tone === 'ok'),
      stops: ['tasks', 'events'],
      tone: 'ok',
      caption: raceCaptions.tasks,
      travelMs: 900,
      holdMs: 2000,
    },
    { links: ['check-save'], reverse: true, lanes: settled, travelMs: 250, holdMs: 0 },
    { links: ['receive-check'], reverse: true, lanes: settled, travelMs: 250, holdMs: 0 },
    { links: ['caller-receive'], reverse: true, lanes: settled, travelMs: 700, holdMs: 0 },
  ];
};

const raceFirstLeg: Leg = {
  links: ['caller-receive'],
  lanes: editors.map(({ id }) => ({ label: id, tone: 'signal' })),
  stops: ['receive'],
  caption: raceCaptions.receive,
  travelMs: 900,
  holdMs: 2000,
};

export const useConcurrentEditRun = () => {
  const workspaceId = useDemoSessionStore(selectWorkspaceId);
  const { mutateAsync: createTask } = useCreateTask();
  const { mutateAsync: updateTask } = useUpdateTask();
  const fetchTask = useFetchTask();
  const { run, isPlaying } = useJourneyRun();
  const [race, setRace] = useState<EditCall[]>([]);
  const [retry, setRetry] = useState<EditCall | null>(null);

  const saveTogether = async () => {
    setRace([]);
    setRetry(null);
    const answers = await run<EditCall[]>({
      firstLeg: raceFirstLeg,
      send: async () => {
        // A fresh action per race, so both people really start from version 1.
        const created = await createTask({
          workspaceId,
          idempotencyKey: `demo-${crypto.randomUUID()}`,
          body: { title: 'Prepare the design review' },
        });
        const { data: task } = created;
        if (!task) return [{ editor: editors[0], exchange: created }];

        return Promise.all(editors.map(async (editor) => ({
          editor,
          exchange: await updateTask({ workspaceId, id: task.id, version: task.version, body: editor.body }),
        })));
      },
      toLegs: (calls) => (findSaved(calls)
        ? createRaceLegs(calls)
        : createJourney.rest({ failedAt: findFailedStop(calls[0].exchange) ?? 'receive' })),
    });
    if (answers) setRace(answers);
  };

  const refused = race.find(({ exchange }) => exchange.status === 412);
  const saved = findSaved(race)?.exchange.data;

  const reloadAndRetry = async () => {
    if (!refused || !saved) return;
    const answer = await run<EditCall>({
      receiveCaption: retryCaptions.receive,
      send: async () => {
        const current = await fetchTask({ workspaceId, id: saved.id });
        const exchange = current.data
          ? await updateTask({
              workspaceId, id: saved.id, version: current.data.version, body: refused.editor.body,
            })
          : current;
        return { editor: refused.editor, exchange };
      },
      toLegs: ({ exchange }) => createJourney.rest({
        failedAt: findFailedStop(exchange),
        tables: ['tasks', 'events'],
        captions: retryCaptions,
      }),
    });
    if (answer) setRetry(answer);
  };

  const getOutcome = (id: EditorId) => {
    const exchange = retry?.editor.id === id ? retry.exchange : race.find(({ editor }) => editor.id === id)?.exchange;
    if (!exchange) return null;
    return exchange.status === 200 ? 'saved' as const : 'refused' as const;
  };

  return {
    saveTogether,
    reloadAndRetry,
    isPlaying,
    race,
    retry,
    refused,
    getOutcome,
    canRetry: Boolean(refused && saved && retry?.exchange.status !== 200),
  };
};
