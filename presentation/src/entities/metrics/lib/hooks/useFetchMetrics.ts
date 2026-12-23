import { useQueryClient } from '@tanstack/react-query';
import { useCallback } from 'react';

import { metricsApi } from '../../model/api/metrics.api';
import { metricsKeys } from '../../model/const/metrics.keys';

/** Reads the service's Prometheus numbers on demand. */
export const useFetchMetrics = () => {
  const queryClient = useQueryClient();

  return useCallback(() => queryClient.fetchQuery({
    queryKey: metricsKeys.base,
    queryFn: metricsApi.read,
    staleTime: 0,
  }), [queryClient]);
};
