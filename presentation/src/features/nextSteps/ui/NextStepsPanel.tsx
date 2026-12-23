import { useJourneyRun } from '@entities/journey';
import { classNames } from '@shared/lib';
import { useState } from 'react';

import { type NextStep, nextSteps } from '../model/const/steps.const';
import cls from './NextStepsPanel.module.scss';

/** Plays a planned link on the map. No request is sent: these parts do not exist yet. */
export const NextStepsPanel = ({ className }: { className?: string }) => {
  const { run } = useJourneyRun();
  const [selected, setSelected] = useState<string | null>(null);

  const select = ({ name, leg }: NextStep) => {
    setSelected(name);
    // Explain first, so the text is there while the packet travels.
    void run({
      firstLeg: { ...leg, links: [], travelMs: 0 },
      send: () => Promise.resolve(name),
      toLegs: () => [leg],
    });
  };

  return (
    <section className={classNames(cls.steps, className)} aria-label="Proposed order">
      {nextSteps.map((step) => (
        <button
          key={step.name}
          type="button"
          aria-pressed={selected === step.name}
          className={cls.step}
          onClick={() => select(step)}
        >
          {step.name}
        </button>
      ))}
    </section>
  );
};
