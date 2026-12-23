import type { NodeId } from '@entities/journey';

/** 24 × 24 line icons drawn for this map. */
export const icons: Record<NodeId, string> = {
  meeting: 'M9 11a3.5 3.5 0 1 0 0-7 3.5 3.5 0 0 0 0 7ZM2.5 20c.4-4 3-6 6.5-6s6.1 2 6.5 6M16 4.5a3.2 3.2 0 0 1 0 6M18 14.3c2 .8 3.2 2.7 3.5 5.7',
  notetaker: 'M6 3h9l4 4v14H6ZM15 3v4h4M9 11h7M9 14.5h7M9 18h4',
  react: 'M3 4.5h18v15H3ZM3 9h18M6 6.8h.01M8.5 6.8h.01',
  php: 'M4 4h16v6.5H4ZM4 13.5h16V20H4ZM7.5 7.2h.01M7.5 16.8h.01M11 7.2h5M11 16.8h5',
  receive: 'M12 3v10M8 9.5l4 4 4-4M4 14v6h16v-6',
  check: 'M12 3l7.5 3v5.5c0 4.5-3 7.5-7.5 9.5-4.5-2-7.5-5-7.5-9.5V6ZM8.5 12l2.5 2.5 4.5-5',
  save: 'M5 11h14v9.5H5ZM8 11V7.5a4 4 0 0 1 8 0V11M12 14.5v2.5',
  metrics: 'M4 4v16h16M8 16v-4M12.5 16V8M17 16v-6',
  tasks: 'M4 6.5l1.5 1.5L8 5M4 13l1.5 1.5L8 11.5M4 19.5l1.5 1.5L8 18M11.5 6.5H20M11.5 13H20M11.5 19.5H20',
  keys: 'M8 16a4.5 4.5 0 1 0 0-9 4.5 4.5 0 0 0 0 9ZM12.5 11.5H21M18 11.5V15M8 11.5h.01',
  events: 'M12 21a9 9 0 1 0-9-9M3 6.5V12h5.5M12 7v5l3.5 2.5',
  consumers: 'M6 14.5a2.5 2.5 0 1 0 0-5 2.5 2.5 0 0 0 0 5ZM18 8a2.5 2.5 0 1 0 0-5 2.5 2.5 0 0 0 0 5ZM18 21a2.5 2.5 0 1 0 0-5 2.5 2.5 0 0 0 0 5ZM8.2 10.8l7.6-4M8.2 13.2l7.6 4',
};
