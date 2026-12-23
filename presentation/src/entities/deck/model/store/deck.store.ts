import { create } from 'zustand';

import { slides } from '../const/slides.const';
import type { ReadingLevel, SlideId } from '../types/deck.types';

interface DeckState {
  slideId: SlideId;
  readingLevel: ReadingLevel;
}

interface DeckActions {
  goTo: (id: SlideId) => void;
  goBy: (step: number) => void;
  toggleReadingLevel: () => void;
  reset: () => void;
}

const initialState: DeckState = { slideId: slides[0].id, readingLevel: 'plain' };

export const useDeckStore = create<DeckState & DeckActions>()((set) => ({
  ...initialState,
  goTo: (slideId) => set({ slideId }),
  goBy: (step) => set((state) => {
    const next = slides.findIndex(({ id }) => id === state.slideId) + step;
    return next < 0 || next >= slides.length ? state : { slideId: slides[next].id };
  }),
  toggleReadingLevel: () => set((state) => ({
    readingLevel: state.readingLevel === 'plain' ? 'technical' : 'plain',
  })),
  reset: () => set(initialState),
}));
