import type { Caption, Leg, LinkId, NodeId, Tone } from '../../model/types/journey.types';

export type ServiceStop = Extract<NodeId, 'receive' | 'check' | 'save'>;
type TableStop = Extract<NodeId, 'tasks' | 'keys' | 'events'>;

const steps: { stop: ServiceStop; link: LinkId }[] = [
  { stop: 'receive', link: 'caller-receive' },
  { stop: 'check', link: 'receive-check' },
  { stop: 'save', link: 'check-save' },
];

const tableLinks: Record<TableStop, LinkId> = { tasks: 'save-tasks', keys: 'save-keys', events: 'save-events' };

export interface JourneyPlan {
  /** Where the service refused the request, or null when it reached the tables. */
  failedAt: ServiceStop | null;
  /** Tables touched at the end; the first one is explained. */
  tables?: TableStop[];
  tablesTone?: Tone;
  captions?: Partial<Record<NodeId, Caption>>;
  /** The answer disappears before the caller gets it. */
  isAnswerLost?: boolean;
}

const createFirstLeg = (caption?: Caption): Leg => ({
  links: ['caller-receive'], stops: ['receive'], caption, travelMs: 900, holdMs: 1500,
});

const createReturn = (from: ServiceStop, tone: Tone, isAnswerLost = false): Leg[] => steps
  .slice(0, steps.findIndex(({ stop }) => stop === from) + 1)
  .reverse()
  .map(({ link }) => {
    const isLast = link === 'caller-receive';
    return {
      links: [link],
      reverse: true,
      tone,
      isLost: isLast && isAnswerLost,
      travelMs: isLast ? (isAnswerLost ? 1200 : 500) : 200,
      holdMs: 0,
    };
  });

/** Everything after the first leg, once the answer is known. */
const createRest = ({
  failedAt, tables = [], tablesTone = 'ok', captions = {}, isAnswerLost,
}: JourneyPlan): Leg[] => {
  if (failedAt === 'receive') {
    return [
      { links: [], stops: ['receive'], tone: 'fail', caption: captions.receive, travelMs: 0, holdMs: 700 },
      ...createReturn('receive', 'fail'),
    ];
  }

  const lastStep = failedAt === 'check' ? 1 : 2;
  const inward: Leg[] = steps.slice(1, lastStep + 1).map(({ link, stop }) => ({
    links: [link],
    stops: [stop],
    tone: stop === failedAt ? 'fail' : 'signal',
    caption: captions[stop],
    travelMs: 500,
    holdMs: 2000,
  }));
  if (failedAt) return [...inward, ...createReturn(failedAt, 'fail')];

  return [
    ...inward,
    {
      links: tables.map((table) => tableLinks[table]),
      stops: tables,
      tone: tablesTone,
      caption: tables[0] && captions[tables[0]],
      travelMs: 900,
      holdMs: 1800,
    },
    ...createReturn('save', tablesTone, isAnswerLost),
  ];
};

export const createJourney = { firstLeg: createFirstLeg, rest: createRest };
