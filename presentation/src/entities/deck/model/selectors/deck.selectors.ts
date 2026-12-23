import type { useDeckStore } from '../store/deck.store';

type State = ReturnType<typeof useDeckStore.getState>;

export const selectSlideId = (state: State) => state.slideId;
export const selectReadingLevel = (state: State) => state.readingLevel;
export const selectGoTo = (state: State) => state.goTo;
export const selectGoBy = (state: State) => state.goBy;
export const selectToggleReadingLevel = (state: State) => state.toggleReadingLevel;
