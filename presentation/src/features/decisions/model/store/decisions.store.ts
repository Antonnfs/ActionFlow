import { create } from 'zustand';

interface DecisionsState {
  /** Marked during the talk; kept in memory only. */
  agreedIds: string[];
}

interface DecisionsActions {
  toggle: (id: string) => void;
  reset: () => void;
}

const initialState: DecisionsState = { agreedIds: [] };

export const useDecisionsStore = create<DecisionsState & DecisionsActions>()((set) => ({
  ...initialState,
  toggle: (id) => set(({ agreedIds }) => ({
    agreedIds: agreedIds.includes(id) ? agreedIds.filter((agreed) => agreed !== id) : [...agreedIds, id],
  })),
  reset: () => set(initialState),
}));
