import { useQueryClient } from '@tanstack/react-query';
import { useCallback } from 'react';

import { type GetTaskParams, taskApi } from '../../model/api/task.api';
import { taskKeys } from '../../model/const/task.keys';

/** Reads one task on demand. Never cached: each click must be a real call. */
export const useFetchTask = () => {
  const queryClient = useQueryClient();

  return useCallback((params: GetTaskParams) => queryClient.fetchQuery({
    queryKey: taskKeys.byId(params.workspaceId ?? 'none', params.id),
    queryFn: () => taskApi.getById(params),
    staleTime: 0,
  }), [queryClient]);
};
