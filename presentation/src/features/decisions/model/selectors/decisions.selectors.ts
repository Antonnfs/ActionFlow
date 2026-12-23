import type { useDecisionsStore } from '../store/decisions.store';

type State = ReturnType<typeof useDecisionsStore.getState>;

export const selectAgreedIds = (state: State) => state.agreedIds;
export const selectToggleDecision = (state: State) => state.toggle;
export const selectResetDecisions = (state: State) => state.reset;
