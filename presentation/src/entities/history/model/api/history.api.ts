import { request } from '@shared/api/request';
import { endpoints } from '@shared/const/endpoints.const';

import type { HistoryList } from '../types/history.types';

export const historyApi = {
  listByTask: (workspaceId: string, taskId: string) => request<HistoryList>({
    method: 'GET',
    url: endpoints.DEMO_EVENTS,
    params: { task_id: taskId },
    headers: { 'X-Workspace-ID': workspaceId },
  }),
};
