import type { Caption, NodeId } from '@entities/journey';
import type { HttpMethod } from '@shared/types/api.types';

export type OperationId = 'create' | 'list' | 'open' | 'change' | 'delete';

export interface Operation {
  id: OperationId;
  name: string;
  method: HttpMethod;
  needsTask: boolean;
  needsVersion: boolean;
  defaultBody?: string;
  /** Tables reached when the request is accepted. */
  tables: ('tasks' | 'events')[];
  captions: Partial<Record<NodeId, Caption>>;
}

const accepted = {
  plain: 'The change and its history entry are saved together.',
  technical: 'One transaction writes tasks and outbox_events.',
};

const conditional = {
  plain: 'It writes only if nobody changed the action in the meantime.',
  technical: 'The statement has version = $3 in its WHERE clause and matches one row or none.',
};

const reading = {
  check: {
    plain: 'Reading changes nothing, so there are no status rules to check.',
    technical: 'Filters and IDs were already validated; the service passes them on to the store.',
  },
  save: {
    plain: 'It searches only among this company’s actions.',
    technical: 'A SELECT with workspace_id in its WHERE clause.',
  },
  tasks: {
    plain: 'The search is finished. Nothing was changed.',
    technical: 'A read writes nothing: no new version and no event.',
  },
};

export const operations: Operation[] = [
  {
    id: 'create', name: 'Create', method: 'POST', needsTask: false, needsVersion: false,
    defaultBody: '{\n  "title": "Write the meeting summary",\n  "priority": "normal"\n}',
    tables: ['tasks', 'events'],
    captions: {
      save: {
        plain: 'It saves the action and a history entry. This request has no retry protection.',
        technical: 'Without an Idempotency-Key, TaskStore.Create() writes the task and its event only.',
      },
      tasks: accepted,
    },
  },
  {
    id: 'list', name: 'List', method: 'GET', needsTask: false, needsVersion: false,
    tables: ['tasks'], captions: reading,
  },
  {
    id: 'open', name: 'Open', method: 'GET', needsTask: true, needsVersion: false,
    tables: ['tasks'], captions: reading,
  },
  {
    id: 'change', name: 'Change', method: 'PATCH', needsTask: true, needsVersion: true,
    defaultBody: '{\n  "status": "in_progress"\n}',
    tables: ['tasks', 'events'],
    captions: {
      check: {
        plain: 'It checks the new values and whether the status may change this way.',
        technical: 'Patch.Validate(), then the version comparison, then CanTransitionTo().',
      },
      save: conditional,
      tasks: accepted,
    },
  },
  {
    id: 'delete', name: 'Delete', method: 'DELETE', needsTask: true, needsVersion: true,
    tables: ['tasks', 'events'],
    captions: {
      check: {
        plain: 'An action can be deleted in any status, so there is nothing to refuse here.',
        technical: 'Service.Delete() builds the TaskDeleted event and passes the version on.',
      },
      save: conditional,
      tasks: accepted,
    },
  },
];
