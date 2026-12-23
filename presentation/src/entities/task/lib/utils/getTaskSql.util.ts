import type { Exchange } from '@shared/types/api.types';

import { taskSql } from '../../model/const/sql.const';

/** The SQL behind an answer, derived from the code path in the Go service. */
export const getTaskSql = ({
  method, url, status, requestHeaders, responseHeaders,
}: Exchange<unknown>): string => {
  if (method === 'POST') {
    if (status === 409 || responseHeaders['idempotent-replayed']) return taskSql.knownKey;
    if (status !== 201) return taskSql.none;
    return requestHeaders['Idempotency-Key'] ? taskSql.create : taskSql.createWithoutKey;
  }
  if (method === 'GET') {
    if (status !== 200 && status !== 404) return taskSql.none;
    return url.endsWith('/tasks') ? taskSql.list : taskSql.read;
  }
  if (method === 'DELETE') {
    if (status === 204) return taskSql.remove;
    return status === 404 || status === 412 ? taskSql.refusedRemove : taskSql.none;
  }
  if (status === 200) return taskSql.update;
  if (status === 412) return taskSql.staleUpdate;
  return status === 409 || status === 404 ? taskSql.readBeforeRefusal : taskSql.none;
};
