import type { NodeId } from '@entities/journey';

/** existing = already in the product, built = done in ActionFlow, planned = not built yet. */
export type NodeState = 'existing' | 'built' | 'planned';

export interface MapNode {
  id: NodeId;
  x: number;
  y: number;
  width: number;
  height: number;
  state: NodeState;
  layout: 'column' | 'row';
  name: string;
  /** Second line in the technical reading level. */
  codeName?: string;
  note?: string;
  plain: string;
  technical: string;
}

export const nodes: MapNode[] = [
  {
    id: 'meeting', x: 40, y: 335, width: 170, height: 120, state: 'existing', layout: 'column',
    name: 'Meeting', note: 'Zoom, Teams, Meet',
    plain: 'People talk and agree on what happens next.',
    technical: 'ActionFlow stores only a meeting_id. It does not know which platform hosted the call.',
  },
  {
    id: 'notetaker', x: 270, y: 335, width: 200, height: 120, state: 'existing', layout: 'column',
    name: 'AI notetaker', note: 'finds agreed actions',
    plain: 'Listens to the meeting and finds the agreed actions. Sending them to ActionFlow is planned.',
    technical: 'Will call POST /v1/tasks with source "ai". The link is planned: ActionFlow makes no LLM calls itself.',
  },
  {
    id: 'react', x: 40, y: 510, width: 170, height: 120, state: 'existing', layout: 'column',
    name: 'React app', note: 'what people see',
    plain: 'Where people will see their actions and update them. Showing actions here is planned.',
    technical: 'Will reach the API through a gateway, follow next_cursor and send If-Match. Types can come from OpenAPI.',
  },
  {
    id: 'php', x: 270, y: 510, width: 200, height: 120, state: 'existing', layout: 'column',
    name: 'PHP monolith', note: 'people and meetings',
    plain: 'Knows the people, companies and meetings. It keeps that job. Connecting it is planned.',
    technical: 'Owns users, meetings, workspaces and login. ActionFlow stores their IDs and never writes to PHP tables.',
  },
  {
    id: 'receive', x: 580, y: 320, width: 118, height: 150, state: 'built', layout: 'column',
    name: 'Receive', codeName: 'httpapi',
    plain: 'ActionFlow takes the action in and asks which company it belongs to.',
    technical: 'Assigns a request ID, reads the workspace from X-Workspace-ID (demo only), then decodes strict JSON.',
  },
  {
    id: 'check', x: 726, y: 320, width: 118, height: 150, state: 'built', layout: 'column',
    name: 'Check', codeName: 'task',
    plain: 'It checks the rules. Every action needs a title, and one found by AI must name its meeting.',
    technical: 'CreateParams.Normalize() trims, sets defaults and validates. RequestHash() then makes a SHA-256 of the input.',
  },
  {
    id: 'save', x: 872, y: 320, width: 118, height: 150, state: 'built', layout: 'column',
    name: 'Save', codeName: 'postgres',
    plain: 'It saves three things together. If one of them fails, none is kept.',
    technical: 'TaskStore.CreateIdempotent() runs three inserts in one transaction, using bind parameters only.',
  },
  {
    id: 'metrics', x: 580, y: 545, width: 410, height: 75, state: 'built', layout: 'row',
    name: 'Health and traffic numbers', codeName: 'Prometheus /metrics, own port',
    plain: 'Shows whether the service is healthy, how busy it is and how fast it answers.',
    technical: 'Latency per route, conflicts by reason, replays and connection pool. Labels never contain IDs.',
  },
  {
    id: 'tasks', x: 1106, y: 306, width: 188, height: 92, state: 'built', layout: 'row',
    name: 'Actions', codeName: 'tasks',
    plain: 'The action itself, a note that prevents duplicates and a history entry are saved as one.',
    technical: 'tasks, idempotency_keys and outbox_events commit together, so an event exists only if the change does.',
  },
  {
    id: 'keys', x: 1106, y: 417, width: 188, height: 92, state: 'built', layout: 'row',
    name: 'Retry notes', codeName: 'idempotency_keys',
    plain: 'Remembers each request for 30 days, so sending it twice does not create a second action.',
    technical: 'Primary key (workspace_id, operation, idempotency_key), with the request hash and a task snapshot.',
  },
  {
    id: 'events', x: 1106, y: 528, width: 188, height: 92, state: 'built', layout: 'row',
    name: 'History', codeName: 'outbox_events',
    plain: 'Notes that something changed, without copying what the action says.',
    technical: 'Transactional outbox: IDs, type, version and changed field names only. Nothing publishes it yet.',
  },
  {
    id: 'consumers', x: 1390, y: 528, width: 170, height: 92, state: 'planned', layout: 'column',
    name: 'Other services',
    plain: 'Reminders, reports or integrations could react to changes. This is not built yet.',
    technical: 'Needs an at-least-once publisher and consumers that drop duplicates by event_id and order by version.',
  },
];

export const serviceNodeIds: NodeId[] = ['receive', 'check', 'save', 'metrics', 'tasks', 'keys', 'events'];
