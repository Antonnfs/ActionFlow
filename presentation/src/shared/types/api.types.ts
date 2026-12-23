export type HttpMethod = 'GET' | 'POST' | 'PATCH' | 'DELETE';

/** RFC 9457 error body returned by ActionFlow. */
export interface Problem {
  type: string;
  title: string;
  status: number;
  detail?: string;
  request_id?: string;
  errors?: { pointer: string; detail: string }[];
}

/** One real HTTP call, kept whole so a slide can show both sides of it. */
export interface Exchange<TData> {
  method: HttpMethod;
  url: string;
  /** Including the question mark; empty without parameters. */
  query: string;
  requestHeaders: Record<string, string>;
  requestBody?: unknown;
  /** 0 when no answer from ActionFlow arrived. */
  status: number;
  responseHeaders: Record<string, string>;
  data: TData | null;
  problem: Problem | null;
  /** Measured in the browser, so it includes the local proxy. */
  durationMs: number;
}
