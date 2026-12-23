import { useQuery } from '@tanstack/react-query';

import { taskApi } from '../../model/api/task.api';
import { taskKeys } from '../../model/const/task.keys';

export const useLatestTasks = (workspaceId: string) => useQuery({
  queryKey: taskKeys.latest(workspaceId),
  queryFn: () => taskApi.listLatest(workspaceId),
});
