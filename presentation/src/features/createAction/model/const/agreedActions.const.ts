import type { TaskPriority } from '@entities/task';

export interface AgreedAction {
  title: string;
  priority: TaskPriority;
  dueInDays: number;
}

/** Synthetic examples of what a meeting could agree. */
export const agreedActions: AgreedAction[] = [
  { title: 'Send the pricing summary to the client', priority: 'high', dueInDays: 7 },
  { title: 'Book a follow-up session with the design team', priority: 'normal', dueInDays: 14 },
  { title: 'Collect feedback on the onboarding flow', priority: 'low', dueInDays: 21 },
];
