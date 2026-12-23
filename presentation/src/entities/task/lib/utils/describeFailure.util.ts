import type { Exchange } from '@shared/types/api.types';

/** Fallback for answers a slide does not expect, such as a stopped service. */
export const describeFailure = ({ status, problem }: Exchange<unknown>) => (status === 0
  ? {
      tone: 'fail' as const,
      title: 'ActionFlow did not answer',
      detail: 'Run “./scripts/present.sh” in the project folder, wait for “ready” below, then try again.',
    }
  : {
      tone: 'fail' as const,
      title: 'Not accepted',
      detail: problem?.detail ?? 'The service refused the request.',
    });
