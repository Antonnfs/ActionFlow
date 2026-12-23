import { create } from 'zustand';

import type { Caption, Leg, NodeId, Tone } from '../types/journey.types';

interface JourneyState {
  /** Changes on every start or reset, which cancels a journey still playing. */
  runId: number;
  isPlaying: boolean;
  leg: Leg | null;
  legIndex: number;
  reached: Partial<Record<NodeId, Tone>>;
  /** What each reached part did in this run, when it differs from its default text. */
  captions: Partial<Record<NodeId, Caption>>;
  /** The part explained in the caption: the last one reached or clicked. */
  focusedNode: NodeId | null;
}

interface JourneyActions {
  start: () => number;
  travel: (leg: Leg) => void;
  arrive: (leg: Leg) => void;
  finish: () => void;
  focus: (node: NodeId | null) => void;
  /** Marks one part and explains it, without a journey. */
  explain: (node: NodeId, caption: Caption, tone: Tone) => void;
  reset: () => void;
}

const initialState: Omit<JourneyState, 'runId'> = {
  isPlaying: false,
  leg: null,
  legIndex: 0,
  reached: {},
  captions: {},
  focusedNode: null,
};

export const useJourneyStore = create<JourneyState & JourneyActions>()((set, get) => ({
  ...initialState,
  runId: 0,
  start: () => {
    set((state) => ({ ...initialState, isPlaying: true, runId: state.runId + 1 }));
    return get().runId;
  },
  travel: (leg) => set((state) => ({ leg, legIndex: state.legIndex + 1 })),
  arrive: (leg) => set((state) => {
    const stops = leg.stops ?? [];
    const tone = leg.tone ?? 'signal';
    return {
      reached: { ...state.reached, ...Object.fromEntries(stops.map((stop) => [stop, tone])) },
      captions: leg.caption && stops[0] ? { ...state.captions, [stops[0]]: leg.caption } : state.captions,
      focusedNode: stops[0] ?? state.focusedNode,
    };
  }),
  finish: () => set({ isPlaying: false, leg: null }),
  focus: (focusedNode) => set({ focusedNode }),
  explain: (node, caption, tone) => set((state) => ({
    ...initialState,
    runId: state.runId + 1,
    reached: { [node]: tone },
    captions: { [node]: caption },
    focusedNode: node,
  })),
  reset: () => set((state) => ({ ...initialState, runId: state.runId + 1 })),
}));
