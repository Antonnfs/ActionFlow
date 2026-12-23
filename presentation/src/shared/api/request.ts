import { axiosClient } from '@shared/config/axios/axiosClient.config';
import type { Exchange, HttpMethod, Problem } from '@shared/types/api.types';

interface RequestOptions {
  method: HttpMethod;
  url: string;
  params?: Record<string, string | number>;
  headers?: Record<string, string>;
  body?: unknown;
  /** Send `body` exactly as typed, even when it is not valid JSON. */
  isRawBody?: boolean;
  /** Expect plain text (Prometheus) instead of JSON. */
  isText?: boolean;
}

const shownHeaders = ['content-type', 'location', 'etag', 'idempotent-replayed', 'x-request-id'];

const isJson = (contentType: string) => /[/+]json/.test(contentType);

/** Sends one request and never throws for HTTP or network failures. */
export const request = async <TData>(options: RequestOptions): Promise<Exchange<TData>> => {
  const { method, url, params, headers = {}, body, isRawBody = false, isText = false } = options;
  const query = params ? `?${new URLSearchParams(Object.entries(params).map(([name, value]) => [name, String(value)]))}` : '';
  const base = { method, url, query, requestHeaders: headers, requestBody: body };
  const startedAt = performance.now();

  try {
    const response = await axiosClient.request({
      method,
      url,
      params,
      data: body,
      ...(isRawBody && { transformRequest: (data: unknown) => data }),
      headers: body === undefined ? headers : { 'Content-Type': 'application/json', ...headers },
    });
    const durationMs = performance.now() - startedAt;
    const contentType = String(response.headers['content-type'] ?? '');
    const isOk = response.status >= 200 && response.status < 300;

    // Anything that is not JSON comes from the proxy, not from ActionFlow.
    const isExpectedText = isText && isOk && contentType.startsWith('text/plain');
    if (response.status !== 204 && !isJson(contentType) && !isExpectedText) {
      return { ...base, status: 0, responseHeaders: {}, data: null, problem: null, durationMs };
    }

    return {
      ...base,
      status: response.status,
      responseHeaders: Object.fromEntries(
        shownHeaders
          .filter((name) => response.headers[name] !== undefined)
          .map((name) => [name, String(response.headers[name])]),
      ),
      data: isOk && response.status !== 204 ? (response.data as TData) : null,
      problem: isOk ? null : (response.data as Problem),
      durationMs,
    };
  } catch {
    return {
      ...base,
      status: 0,
      responseHeaders: {},
      data: null,
      problem: null,
      durationMs: performance.now() - startedAt,
    };
  }
};
