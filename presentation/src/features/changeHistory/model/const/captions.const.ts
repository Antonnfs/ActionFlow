import type { Caption, NodeId } from '@entities/journey';

export const lifeCaptions: Partial<Record<NodeId, Caption>> = {
  check: {
    plain: 'It tries five changes. One breaks the status rules and is refused.',
    technical: 'POST, PATCH, PATCH (refused with 409), PATCH and DELETE, sent one after another.',
  },
  save: {
    plain: 'Each accepted change is saved together with its history entry.',
    technical: 'The change and its outbox INSERT share one transaction, so neither can exist without the other.',
  },
  events: {
    plain: 'Four changes, four entries. The refused one left nothing, and the history outlives the deleted action.',
    technical: 'outbox_events has no foreign key to tasks. published_at stays NULL, because nothing publishes events yet.',
  },
};

export const numbersCaption: Caption = {
  plain: 'The service counts its own work, so problems can be noticed before people complain.',
  technical: 'Prometheus counters and histograms on a separate port, labelled by route pattern and status. Never by ID.',
};
