import type { Exchange } from '@shared/types/api.types';

/**
 * Where the service refused a request, derived from the real status code. The
 * API does not report its internal steps, so this follows the code path in
 * handlers.go and service.go; it is not a trace. Null means it reached the tables.
 */
export const findFailedStop = ({ method, status }: Exchange<unknown>): 'receive' | 'check' | 'save' | null => {
  if (status >= 200 && status < 300) return null;
  if (status === 422) return 'check';
  // An unknown or changed key is only found in the tables; so is a missing task.
  if (method === 'POST' && status === 409) return null;
  if (method === 'GET' && status === 404) return null;
  if (method === 'PATCH' && (status === 409 || status === 404)) return 'check';
  // DELETE has no earlier check: the conditional statement itself finds nothing.
  if (method === 'DELETE' && status === 404) return 'save';
  // The conditional UPDATE is the real guard; an earlier check may answer first.
  if (status === 412 || status === 500) return 'save';
  return 'receive';
};
