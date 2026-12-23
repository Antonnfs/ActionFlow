import { selectReadingLevel, useDeckStore } from '@entities/deck';
import { selectCaptions, selectFocusedNode, useJourneyStore } from '@entities/journey';
import { classNames } from '@shared/lib';

import { nodes } from '../model/const/nodes.const';
import cls from './MapCaption.module.scss';
import type { NodeNames } from './SystemMap';

interface MapCaptionProps {
  hint: string;
  nodeNames?: NodeNames;
  className?: string;
}

/** Explains the part that was reached or selected last, at the current reading level. */
export const MapCaption = ({ hint, nodeNames = {}, className }: MapCaptionProps) => {
  const readingLevel = useDeckStore(selectReadingLevel);
  const focusedNode = useJourneyStore(selectFocusedNode);
  const captions = useJourneyStore(selectCaptions);
  const node = nodes.find(({ id }) => id === focusedNode);

  return (
    <p className={classNames(cls.caption, className)} aria-live="polite">
      {node ? (
        <>
          <strong className={cls.name}>{nodeNames[node.id] ?? node.name}</strong>
          <span>{(captions[node.id] ?? node)[readingLevel]}</span>
        </>
      ) : <span className={cls.hint}>{hint}</span>}
    </p>
  );
};
