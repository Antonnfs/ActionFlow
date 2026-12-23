import type { Caption, NodeId } from '@entities/journey';

import type { VisitorId } from './visitors.const';

const find: Caption = {
  plain: 'It searches only among the actions of the company that is asking.',
  technical: 'TaskStore.Get(): every query has workspace_id in its WHERE clause, next to the task ID.',
};

const check: Caption = {
  plain: 'Reading changes nothing, so there are no rules to check.',
  technical: 'Service.Get() passes the workspace and the task ID straight to the store.',
};

const receive: Caption = {
  plain: 'ActionFlow asks which company this is.',
  technical: 'requireWorkspace reads X-Workspace-ID. This header is a demo stand-in and can be faked; real login is still to come.',
};

export const captions: Record<VisitorId, Partial<Record<NodeId, Caption>>> = {
  owner: {
    receive,
    check,
    save: find,
    tasks: {
      plain: 'Company A owns this action, so it is found.',
      technical: 'One row matches id and workspace_id: 200 with the task and its ETag.',
    },
  },
  other: {
    receive,
    check,
    save: find,
    tasks: {
      plain: 'Nothing is found. Company B is not even told that the action exists.',
      technical: 'No row matches both values: 404, not 403, so the answer does not reveal that the ID exists.',
    },
  },
  unknown: {
    receive: {
      plain: 'Without a company, the request stops at the door.',
      technical: 'requireWorkspace returns 401 before any handler or query runs.',
    },
  },
};
