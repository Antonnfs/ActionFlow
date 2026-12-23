import { classNames } from '@shared/lib';
import type { Exchange } from '@shared/types/api.types';
import { useState } from 'react';

import cls from './ExchangeView.module.scss';

export interface ShownCall {
  /** Tells calls apart when a slide sends more than one. */
  label: string;
  exchange: Exchange<unknown>;
  sql: string;
}

const tabs = ['Request', 'Response', 'SQL'] as const;
type Tab = typeof tabs[number];

const formatHeaders = (headers: Record<string, string>) => Object.entries(headers)
  .map(([name, value]) => `${name}: ${value}`)
  .join('\n');

const formatBody = (value: unknown) => {
  if (value === undefined || value === null) return '';
  return `\n\n${typeof value === 'string' ? value : JSON.stringify(value, null, 2)}`;
};

const formatTab = (tab: Tab, call?: ShownCall) => {
  if (!call) return 'Use a button below to see the real call here.';

  const { method, url, query, requestHeaders, requestBody, status, responseHeaders, data, problem } = call.exchange;
  if (tab === 'Request') return `${method} ${url}${query}\n${formatHeaders(requestHeaders)}${formatBody(requestBody)}`;
  if (tab === 'SQL') return call.sql;
  if (status === 0) return 'No answer from ActionFlow.';
  return `HTTP ${status}\n${formatHeaders(responseHeaders)}${formatBody(data ?? problem)}`;
};

/** The calls for engineers: what was sent, what came back, and the SQL behind it. */
export const ExchangeView = ({ calls }: { calls: ShownCall[] }) => {
  const [tab, setTab] = useState<Tab>('Request');
  const [callIndex, setCallIndex] = useState(0);
  const call = calls[callIndex] ?? calls[0];

  return (
    <div className={cls.view}>
      {calls.length > 1 && (
        <div className={cls.calls} role="group" aria-label="Calls">
          {calls.map(({ label }, index) => (
            <button
              key={label}
              type="button"
              aria-pressed={calls[index] === call}
              className={cls.call}
              onClick={() => setCallIndex(index)}
            >
              {label}
            </button>
          ))}
        </div>
      )}
      <div className={cls.tabs} role="group" aria-label="Parts of the call">
        {tabs.map((name) => (
          <button
            key={name}
            type="button"
            aria-pressed={tab === name}
            className={classNames(cls.tab, tab === name && cls.active)}
            onClick={() => setTab(name)}
          >
            {name}
          </button>
        ))}
      </div>
      <pre className={cls.code} tabIndex={0}>{formatTab(tab, call)}</pre>
    </div>
  );
};
