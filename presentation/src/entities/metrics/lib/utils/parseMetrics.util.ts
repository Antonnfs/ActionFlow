import type { ServiceNumbers } from '../../model/types/metrics.types';

interface Sample {
  name: string;
  labels: string;
  value: number;
}

const parseLine = (line: string): Sample | null => {
  // Greedy on purpose: label values such as route="/v1/tasks/{id}" contain braces.
  const match = /^(actionflow_\w+)(\{.*\})? (\S+)$/.exec(line);
  return match && { name: match[1], labels: match[2] ?? '', value: Number(match[3]) };
};

/** Keeps only ActionFlow's own lines: no Go runtime or process numbers. */
export const keepServiceLines = (text: string) => text
  .split('\n')
  .filter((line) => /^actionflow_(http_requests|http_request_duration_seconds_(sum|count)|conflicts|idempotent)/.test(line))
  .join('\n');

export const parseMetrics = (text: string): ServiceNumbers => {
  const samples = text.split('\n').map(parseLine).filter((sample) => sample !== null);
  const sum = (name: string, label = '') => samples
    .filter((sample) => sample.name === `actionflow_${name}` && sample.labels.includes(label))
    .reduce((total, { value }) => total + value, 0);

  // Task routes only: health checks would hide the real traffic.
  const route = 'route="/v1/';
  const count = sum('http_request_duration_seconds_count', route);

  return {
    requests: sum('http_requests_total', route),
    averageMs: count > 0 ? (sum('http_request_duration_seconds_sum', route) / count) * 1000 : 0,
    conflicts: sum('conflicts_total'),
    replays: sum('idempotent_replays_total'),
  };
};
