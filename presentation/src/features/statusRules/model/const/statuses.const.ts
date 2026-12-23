import type { TaskStatus } from '@entities/task';

export const statuses: { id: TaskStatus; name: string }[] = [
  { id: 'pending', name: 'Waiting' },
  { id: 'in_progress', name: 'In progress' },
  { id: 'completed', name: 'Done' },
  { id: 'cancelled', name: 'Cancelled' },
];

export const statusNames = Object.fromEntries(statuses.map(({ id, name }) => [id, name])) as Record<TaskStatus, string>;
