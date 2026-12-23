import { request } from '@shared/api/request';
import { endpoints } from '@shared/const/endpoints.const';
import type { HttpMethod } from '@shared/types/api.types';

import type { CreateTaskBody, Task, TaskList, UpdateTaskBody } from '../types/task.types';

export interface CreateTaskParams {
  workspaceId: string;
  idempotencyKey: string;
  body: CreateTaskBody;
}

export interface UpdateTaskParams {
  workspaceId: string;
  id: string;
  version: number;
  body: UpdateTaskBody;
}

export interface GetTaskParams {
  /** Left out on purpose to show what happens without an identity. */
  workspaceId?: string;
  id: string;
}

export interface RawTaskRequest {
  workspaceId: string;
  method: HttpMethod;
  id?: string;
  /** Sent as If-Match exactly as given. */
  ifMatch?: string;
  rawBody?: string;
}

export const taskApi = {
  create: ({ workspaceId, idempotencyKey, body }: CreateTaskParams) => request<Task>({
    method: 'POST',
    url: endpoints.TASKS,
    headers: { 'X-Workspace-ID': workspaceId, 'Idempotency-Key': idempotencyKey },
    body,
  }),

  update: ({ workspaceId, id, version, body }: UpdateTaskParams) => request<Task>({
    method: 'PATCH',
    url: `${endpoints.TASKS}/${id}`,
    headers: { 'X-Workspace-ID': workspaceId, 'If-Match': `"${version}"` },
    body,
  }),

  getById: ({ workspaceId, id }: GetTaskParams) => request<Task>({
    method: 'GET',
    url: `${endpoints.TASKS}/${id}`,
    headers: workspaceId ? { 'X-Workspace-ID': workspaceId } : {},
  }),

  remove: ({ workspaceId, id, version }: Omit<UpdateTaskParams, 'body'>) => request<null>({
    method: 'DELETE',
    url: `${endpoints.TASKS}/${id}`,
    headers: { 'X-Workspace-ID': workspaceId, 'If-Match': `"${version}"` },
  }),

  /** For free exploring: the service, not this page, judges the input. */
  sendRaw: ({ workspaceId, method, id, ifMatch, rawBody }: RawTaskRequest) => request<Task | TaskList>({
    method,
    url: id ? `${endpoints.TASKS}/${encodeURIComponent(id)}` : endpoints.TASKS,
    headers: { 'X-Workspace-ID': workspaceId, ...(ifMatch && { 'If-Match': ifMatch }) },
    body: rawBody,
    isRawBody: true,
  }),

  listLatest: (workspaceId: string) => request<TaskList>({
    method: 'GET',
    url: endpoints.TASKS,
    params: { limit: 20 },
    headers: { 'X-Workspace-ID': workspaceId },
  }),

  listByMeeting: (workspaceId: string, meetingId: string) => request<TaskList>({
    method: 'GET',
    url: endpoints.TASKS,
    params: { meeting_id: meetingId, limit: 100 },
    headers: { 'X-Workspace-ID': workspaceId },
  }),
};
