import { useMutation, useQueryClient } from '@tanstack/react-query';

import { taskApi } from '../../model/api/task.api';
import { taskKeys } from '../../model/const/task.keys';

export const useUpdateTask = () => {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: taskApi.update,
    onSuccess: () => queryClient.invalidateQueries({ queryKey: taskKeys.base }),
  });
};
