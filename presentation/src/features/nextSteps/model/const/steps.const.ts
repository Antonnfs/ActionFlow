import type { Leg } from '@entities/journey';

export interface NextStep {
  name: string;
  leg: Leg;
}

const timing = { travelMs: 1400, holdMs: 0 };

/** A proposed order, based on docs/architecture.md. Nothing here is built yet. */
export const nextSteps: NextStep[] = [
  {
    name: '1. Connect the PHP monolith',
    leg: {
      ...timing,
      links: ['php-receive'],
      stops: ['php', 'receive'],
      caption: {
        plain: 'Your product tells ActionFlow who is asking, for which company, and that the meeting exists.',
        technical: 'REST with service credentials, bounded retries and Idempotency-Keys. Replaces DEV_AUTH with a verified identity.',
      },
    },
  },
  {
    name: '2. Let AI send actions',
    leg: {
      ...timing,
      links: ['caller-receive'],
      stops: ['notetaker', 'receive'],
      caption: {
        plain: 'Agreed actions arrive on their own after each meeting. People cannot see them in the app until step 3.',
        technical: 'The notetaker calls POST /v1/tasks as a service principal, the only one allowed to use source "ai".',
      },
    },
  },
  {
    name: '3. Show them in React',
    leg: {
      ...timing,
      links: ['react-php', 'php-receive'],
      stops: ['react', 'receive'],
      caption: {
        plain: 'People see their actions and update them. This is the first step that users notice.',
        technical: 'Through a gateway or BFF: types from OpenAPI, If-Match on every change, reload on 412, field errors on 422.',
      },
    },
  },
  {
    name: '4. Tell other services',
    leg: {
      ...timing,
      links: ['events-consumers'],
      stops: ['consumers', 'events'],
      caption: {
        plain: 'Reminders and reports can react to changes. This is only worth building once people use it.',
        technical: 'An at-least-once relay reads outbox_events; consumers drop duplicates by event_id and order by version.',
      },
    },
  },
];
