import { useCallback, useEffect } from 'react';

import { selectIsPlaying, selectResetJourney } from '../../model/selectors/journey.selectors';
import { useJourneyStore } from '../../model/store/journey.store';
import type { Caption, Leg } from '../../model/types/journey.types';
import { createJourney } from '../utils/createJourney.util';
import { playLegs } from '../utils/playLegs.util';

interface RunOptions<TAnswer> {
  send: () => Promise<TAnswer>;
  /** Legs after the first one, chosen from the real answer. */
  toLegs: (answer: TAnswer) => Leg[];
  firstLeg?: Leg;
  receiveCaption?: Caption;
}

/**
 * Sends a real request while its packet travels, then plays the rest of the path.
 * Resolves to null when the slide or the run changed in the meantime.
 */
export const useJourneyRun = () => {
  const isPlaying = useJourneyStore(selectIsPlaying);
  const resetJourney = useJourneyStore(selectResetJourney);

  useEffect(() => resetJourney, [resetJourney]);

  const run = useCallback(async <TAnswer>(options: RunOptions<TAnswer>): Promise<TAnswer | null> => {
    const { send, toLegs, receiveCaption, firstLeg = createJourney.firstLeg(receiveCaption) } = options;
    const runId = useJourneyStore.getState().start();
    const [answer, isCurrent] = await Promise.all([send(), playLegs(runId, [firstLeg])]);
    if (!isCurrent || !(await playLegs(runId, toLegs(answer)))) return null;

    useJourneyStore.getState().finish();
    return answer;
  }, []);

  return { run, isPlaying };
};
