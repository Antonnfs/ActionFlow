import { useJourneyStore } from '../../model/store/journey.store';
import type { Leg } from '../../model/types/journey.types';

const wait = (ms: number) => new Promise((resolve) => {
  setTimeout(resolve, ms);
});

/** Plays legs in order. Resolves to false when another run or a reset took over. */
export const playLegs = async (runId: number, legs: Leg[]): Promise<boolean> => {
  const isCurrent = () => useJourneyStore.getState().runId === runId;

  for (const leg of legs) {
    if (!isCurrent()) return false;
    useJourneyStore.getState().travel(leg);
    await wait(leg.travelMs);
    if (!isCurrent()) return false;
    useJourneyStore.getState().arrive(leg);
    await wait(leg.holdMs);
  }

  return isCurrent();
};
