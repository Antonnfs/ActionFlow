import {
  selectGoBy,
  selectGoTo,
  selectSlideId,
  selectToggleReadingLevel,
  slides,
  useDeckStore,
} from '@entities/deck';
import { useEffect } from 'react';

export const toggleFullscreen = () => {
  if (document.fullscreenElement) void document.exitFullscreen();
  else void document.documentElement.requestFullscreen();
};

const findSlideByHash = () => slides.find(({ id }) => `#${id}` === window.location.hash);

/** Keyboard control and a shareable #slide-id in the address bar. */
export const useDeckControls = () => {
  const slideId = useDeckStore(selectSlideId);
  const goTo = useDeckStore(selectGoTo);
  const goBy = useDeckStore(selectGoBy);
  const toggleReadingLevel = useDeckStore(selectToggleReadingLevel);

  useEffect(() => {
    const applyHash = () => {
      const slide = findSlideByHash();
      if (slide) goTo(slide.id);
    };
    applyHash();
    window.addEventListener('hashchange', applyHash);
    return () => window.removeEventListener('hashchange', applyHash);
  }, [goTo]);

  useEffect(() => useDeckStore.subscribe((state) => {
    if (window.location.hash !== `#${state.slideId}`) window.history.replaceState(null, '', `#${state.slideId}`);
  }), []);

  useEffect(() => {
    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.ctrlKey || event.metaKey || event.altKey) return;
      const target = event.target as HTMLElement;
      if (target.matches('textarea, select, input:not([type="radio"])')) return;
      // Arrows choose an option inside the radio group; Space presses a focused control.
      if (target.matches('input') && event.key.startsWith('Arrow')) return;
      if (target.closest('button, input') && event.key === ' ') return;

      const actions: Record<string, () => void> = {
        'ArrowRight': () => goBy(1),
        ' ': () => goBy(1),
        'PageDown': () => goBy(1),
        'ArrowLeft': () => goBy(-1),
        'PageUp': () => goBy(-1),
        'Home': () => goTo(slides[0].id),
        'End': () => goTo(slides[slides.length - 1].id),
        't': toggleReadingLevel,
        'f': toggleFullscreen,
      };
      const action = actions[event.key.length === 1 ? event.key.toLowerCase() : event.key];
      if (!action) return;
      event.preventDefault();
      action();
    };
    window.addEventListener('keydown', handleKeyDown);
    return () => window.removeEventListener('keydown', handleKeyDown);
  }, [goBy, goTo, toggleReadingLevel]);

  return { slideId, goTo, goBy, toggleReadingLevel };
};
