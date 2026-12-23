export type NodeId
  = | 'meeting' | 'notetaker' | 'react' | 'php' | 'consumers' | 'metrics'
    | 'receive' | 'check' | 'save'
    | 'tasks' | 'keys' | 'events';

export type LinkId
  = | 'meeting-notetaker' | 'react-php' | 'php-receive' | 'receive-metrics' | 'events-consumers'
    | 'caller-receive' | 'receive-check' | 'check-save'
    | 'save-tasks' | 'save-keys' | 'save-events';

export type Tone = 'signal' | 'ok' | 'warn' | 'fail';

export interface Caption {
  plain: string;
  technical: string;
}

/** One packet of a pair, for requests that travel at the same time. */
export interface Lane {
  label: string;
  tone: Tone;
}

/** One hop: packets travel along `links`, then `stops` light up. */
export interface Leg {
  links: LinkId[];
  reverse?: boolean;
  /** Two labelled packets instead of one plain dot. */
  lanes?: Lane[];
  /** The packet disappears half way: the answer never arrives. */
  isLost?: boolean;
  stops?: NodeId[];
  tone?: Tone;
  /** Replaces the default text of the first stop during this run. */
  caption?: Caption;
  travelMs: number;
  holdMs: number;
}
