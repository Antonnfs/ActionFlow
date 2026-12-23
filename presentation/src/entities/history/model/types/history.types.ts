/** One row of outbox_events, as returned by the demo-events service. */
export interface HistoryEvent {
  event_id: string;
  task_id: string;
  event_type: 'TaskCreated' | 'TaskUpdated' | 'TaskDeleted';
  version: number;
  occurred_at: string;
  /** Names of the changed fields, never their values. */
  fields: string[];
  published: boolean;
}

export interface HistoryList {
  items: HistoryEvent[];
}
