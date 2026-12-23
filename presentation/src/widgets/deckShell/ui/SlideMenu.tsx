import { type SlideId, slides } from '@entities/deck';
import { useEffect, useRef, useState } from 'react';

import cls from './SlideMenu.module.scss';

interface SlideMenuProps {
  slideId: SlideId;
  onSelect: (id: SlideId) => void;
}

/** Shows the position in the talk and opens the list of slides. */
export const SlideMenu = ({ slideId, onSelect }: SlideMenuProps) => {
  const [isOpen, setIsOpen] = useState(false);
  const ref = useRef<HTMLElement>(null);
  const index = slides.findIndex(({ id }) => id === slideId);

  useEffect(() => {
    if (!isOpen) return undefined;
    const closeOutside = (event: PointerEvent) => {
      if (!ref.current?.contains(event.target as Node)) setIsOpen(false);
    };
    const closeOnEscape = (event: KeyboardEvent) => {
      if (event.key === 'Escape') setIsOpen(false);
    };
    document.addEventListener('pointerdown', closeOutside);
    document.addEventListener('keydown', closeOnEscape);
    return () => {
      document.removeEventListener('pointerdown', closeOutside);
      document.removeEventListener('keydown', closeOnEscape);
    };
  }, [isOpen]);

  return (
    <nav ref={ref} className={cls.menu} aria-label="Slides">
      <button type="button" aria-expanded={isOpen} className={cls.toggle} onClick={() => setIsOpen(!isOpen)}>
        {index + 1} of {slides.length}: {slides[index].name}
      </button>
      {isOpen && (
        <ol className={cls.list}>
          {slides.map(({ id, name }) => (
            <li key={id}>
              <button
                type="button"
                aria-current={id === slideId ? 'page' : undefined}
                onClick={() => {
                  onSelect(id);
                  setIsOpen(false);
                }}
              >
                {name}
              </button>
            </li>
          ))}
        </ol>
      )}
    </nav>
  );
};
