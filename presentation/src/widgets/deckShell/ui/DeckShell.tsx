import { selectReadingLevel, slides, useDeckStore } from '@entities/deck';
import { useReadiness } from '@entities/health';
import { selectResetJourney, useJourneyStore } from '@entities/journey';
import { selectResetSession, useDemoSessionStore } from '@entities/task';
import { classNames } from '@shared/lib';
import { Button } from '@shared/ui/Button';
import { type ReactNode, useEffect } from 'react';

import { toggleFullscreen, useDeckControls } from '../lib/hooks/useDeckControls';
import { useStageScale } from '../lib/hooks/useStageScale';
import cls from './DeckShell.module.scss';
import { SlideMenu } from './SlideMenu';

const readinessText = {
  checking: 'Checking ActionFlow',
  ready: 'ActionFlow is ready',
  unavailable: 'ActionFlow is not running',
};

interface DeckShellProps {
  children: ReactNode;
  /** Called after "New run" so the slide can drop what it was showing. */
  onNewRun: () => void;
}

export const DeckShell = ({ children, onNewRun }: DeckShellProps) => {
  const scale = useStageScale();
  const { slideId, goTo, goBy, toggleReadingLevel } = useDeckControls();
  const isTechnical = useDeckStore(selectReadingLevel) === 'technical';
  const readiness = useReadiness();
  const resetSession = useDemoSessionStore(selectResetSession);
  const resetJourney = useJourneyStore(selectResetJourney);

  // Each slide starts with a clean map.
  useEffect(resetJourney, [resetJourney, slideId]);

  const startNewRun = () => {
    resetJourney();
    resetSession();
    onNewRun();
  };

  return (
    <div className={cls.viewport}>
      <div className={cls.stage} style={{ transform: `translate(-50%, -50%) scale(${scale})` }}>
        {children}

        <footer className={cls.dock}>
          <p className={classNames(cls.readiness, cls[readiness])} role="status">{readinessText[readiness]}</p>
          <SlideMenu slideId={slideId} onSelect={goTo} />
          <Button theme="quiet" onClick={startNewRun} title="Use a new empty workspace">New run</Button>
          <Button
            theme="quiet"
            aria-pressed={isTechnical}
            aria-keyshortcuts="T"
            title="Shortcut: T"
            onClick={toggleReadingLevel}
          >
            {isTechnical ? 'Show plain view' : 'Show technical view'}
          </Button>
          <Button theme="quiet" aria-keyshortcuts="F" title="Shortcut: F" onClick={toggleFullscreen}>Full screen</Button>
          <Button aria-label="Previous slide" disabled={slideId === slides[0].id} onClick={() => goBy(-1)}>‹</Button>
          <Button aria-label="Next slide" disabled={slideId === slides[slides.length - 1].id} onClick={() => goBy(1)}>›</Button>
        </footer>
      </div>
    </div>
  );
};
