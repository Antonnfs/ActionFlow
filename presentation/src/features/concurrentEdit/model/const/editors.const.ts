import type { UpdateTaskBody } from '@entities/task';

export type EditorId = 'A' | 'B';

export interface Editor {
  id: EditorId;
  role: string;
  change: string;
  body: UpdateTaskBody;
}

export const editors: Editor[] = [
  { id: 'A', role: 'Project lead', change: 'sets the priority to high', body: { priority: 'high' } },
  { id: 'B', role: 'Designer', change: 'marks it as in progress', body: { status: 'in_progress' } },
];
