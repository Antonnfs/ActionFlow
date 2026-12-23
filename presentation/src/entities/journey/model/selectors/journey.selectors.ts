import type { useJourneyStore } from '../store/journey.store';

type State = ReturnType<typeof useJourneyStore.getState>;

export const selectIsPlaying = (state: State) => state.isPlaying;
export const selectLeg = (state: State) => state.leg;
export const selectLegIndex = (state: State) => state.legIndex;
export const selectReached = (state: State) => state.reached;
export const selectFocusedNode = (state: State) => state.focusedNode;
export const selectFocusNode = (state: State) => state.focus;
export const selectExplain = (state: State) => state.explain;
export const selectResetJourney = (state: State) => state.reset;
export const selectCaptions = (state: State) => state.captions;
