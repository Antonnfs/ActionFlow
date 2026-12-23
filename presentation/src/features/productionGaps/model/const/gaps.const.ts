import type { Caption, NodeId } from '@entities/journey';

export interface Gap {
  name: string;
  node: NodeId;
  caption: Caption;
}

/** From “Limitations” in the repository README. Keep both in step. */
export const gaps: Gap[] = [
  {
    name: 'Real login and permissions',
    node: 'receive',
    caption: {
      plain: 'Today the caller just says which company it is. Real login must come from your product.',
      technical: 'DEV_AUTH trusts X-Workspace-ID. A verified identity adapter replaces it behind the Authenticator interface. There are no roles yet.',
    },
  },
  {
    name: 'Checking people and meetings',
    node: 'check',
    caption: {
      plain: 'ActionFlow accepts any person or meeting number. Nobody checks yet that it exists.',
      technical: 'meeting_id and assignee_id are syntax-checked only. The PHP monolith owns existence and membership.',
    },
  },
  {
    name: 'Telling other services',
    node: 'events',
    caption: {
      plain: 'Changes are written down, but nobody is told about them. Reminders are not possible yet.',
      technical: 'There is no relay, broker or consumer. Unpublished rows are deleted after 90 days as well.',
    },
  },
  {
    name: 'How long data is kept',
    node: 'keys',
    caption: {
      plain: 'Retry notes stay for 30 days, even after an action is deleted. The data-protection owner must confirm this.',
      technical: 'idempotency_keys holds a snapshot with title and description for 30 days, outbox_events holds IDs for 90. No immediate erasure.',
    },
  },
  {
    name: 'Protecting the numbers',
    node: 'metrics',
    caption: {
      plain: 'The health numbers have no lock of their own, so they must stay inside the private network.',
      technical: '/metrics has no authentication and must not be public. There is no distributed tracing yet.',
    },
  },
];
