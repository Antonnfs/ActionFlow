import { useQuery } from '@tanstack/react-query';

import { healthApi } from '../../model/api/health.api';
import { healthKeys } from '../../model/const/health.keys';

export type Readiness = 'checking' | 'ready' | 'unavailable';

/** Polls /health/ready, which also checks the database. */
export const useReadiness = (): Readiness => {
  const { data } = useQuery({
    queryKey: healthKeys.ready(),
    queryFn: healthApi.ready,
    refetchInterval: 5000,
  });

  if (!data) return 'checking';
  return data.status === 200 ? 'ready' : 'unavailable';
};
