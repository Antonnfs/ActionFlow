import { selectSlideId, useDeckStore } from '@entities/deck';
import { selectResetDecisions, useDecisionsStore } from '@features/decisions';
import { classNames } from '@shared/lib';
import { DeckShell } from '@widgets/deckShell';
import { MapCaption, MapLegend, SystemMap } from '@widgets/systemMap';
import { useState } from 'react';

import cls from './PresentationPage.module.scss';
import { layoutViews, slideContent } from './slides.const';

export const PresentationPage = () => {
  const slideId = useDeckStore(selectSlideId);
  const resetDecisions = useDecisionsStore(selectResetDecisions);
  const [runNumber, setRunNumber] = useState(0);
  const { title, lead, layout, hint, Panel, nodeNames } = slideContent[slideId];
  const view = layoutViews[layout];

  const startNewRun = () => {
    resetDecisions();
    setRunNumber((number) => number + 1);
  };

  return (
    <DeckShell onNewRun={startNewRun}>
      <main>
        <SystemMap view={view} nodeNames={nodeNames} />
        {title && (
          <header className={cls.header}>
            <h1>{title}</h1>
            <p>{lead}</p>
          </header>
        )}
        {view === 'overview' && <MapLegend className={cls.legend} />}
        {Panel && <Panel key={`${slideId}-${runNumber}`} className={cls[`panel-${layout}`]} />}
        {hint && (
          <MapCaption
            hint={hint}
            nodeNames={nodeNames}
            className={classNames(cls.caption, cls[`caption-${layout}`])}
          />
        )}
      </main>
    </DeckShell>
  );
};
