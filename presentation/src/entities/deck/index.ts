export { slides } from './model/const/slides.const';
export {
  selectGoBy,
  selectGoTo,
  selectReadingLevel,
  selectSlideId,
  selectToggleReadingLevel,
} from './model/selectors/deck.selectors';
export { useDeckStore } from './model/store/deck.store';
export type { ReadingLevel, SlideId } from './model/types/deck.types';
