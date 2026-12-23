import { type Leg, playLegs, useJourneyStore } from '@entities/journey';
import { classNames, useReducedMotion } from '@shared/lib';
import { useEffect } from 'react';

import cls from './CoverIntro.module.scss';

/** Decoration only: no request is sent on the cover. */
const loop: Leg[] = [
  { links: ['caller-receive'], stops: ['receive'], travelMs: 900, holdMs: 250 },
  { links: ['receive-check'], stops: ['check'], travelMs: 400, holdMs: 250 },
  { links: ['check-save'], stops: ['save'], travelMs: 400, holdMs: 250 },
  { links: ['save-tasks', 'save-keys', 'save-events'], stops: ['tasks', 'keys', 'events'], tone: 'ok', travelMs: 900, holdMs: 2400 },
];

export const CoverIntro = ({ className }: { className?: string }) => {
  const isReduced = useReducedMotion();

  useEffect(() => {
    if (isReduced) return undefined;
    // Starts after the slide change has cleared the map.
    const timer = setTimeout(async () => {
      let isCurrent = true;
      while (isCurrent) isCurrent = await playLegs(useJourneyStore.getState().start(), loop);
    }, 900);

    return () => {
      clearTimeout(timer);
      useJourneyStore.getState().reset();
    };
  }, [isReduced]);

  return (
    <header className={classNames(cls.cover, className)}>
      <h1>ActionFlow</h1>
      <p>What was agreed in a meeting, saved and followed up.</p>
      <p className={cls.hint}>Live demo. Press → to start.</p>
    </header>
  );
};
