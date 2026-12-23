import { useQuery } from '@tanstack/react-query';

import { taskApi } from '../../model/api/task.api';
import { taskKeys } from '../../model/const/task.keys';

export const useMeetingTasks = (workspaceId: string, meetingId: string) => useQuery({
  queryKey: taskKeys.meetingTasks(workspaceId, meetingId),
  queryFn: () => taskApi.listByMeeting(workspaceId, meetingId),
});
