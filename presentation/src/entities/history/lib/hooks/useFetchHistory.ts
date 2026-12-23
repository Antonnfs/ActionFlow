import { useQueryClient } from '@tanstack/react-query';
import { useCallback } from 'react';

import { historyApi } from '../../model/api/history.api';
import { historyKeys } from '../../model/const/history.keys';

/** Reads the recorded events of one task on demand. */
export const useFetchHistory = () => {
  const queryClient = useQueryClient();

  return useCallback((workspaceId: string, taskId: string) => queryClient.fetchQuery({
    queryKey: historyKeys.byTask(workspaceId, taskId),
    queryFn: () => historyApi.listByTask(workspaceId, taskId),
    staleTime: 0,
  }), [queryClient]);
};
