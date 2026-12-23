import type { ReadingLevel } from '@entities/deck';
import type { Tone } from '@entities/journey';
import { classNames } from '@shared/lib';
import type { KeyboardEvent } from 'react';

import { icons } from '../model/const/icons.const';
import type { MapNode } from '../model/const/nodes.const';
import cls from './SystemMap.module.scss';

interface NodeTileProps {
  node: MapNode;
  name: string;
  readingLevel: ReadingLevel;
  tone?: Tone;
  isFocused: boolean;
  isHidden: boolean;
  isDisabled: boolean;
  onSelect: () => void;
}

const stateNames = { existing: 'already in the product', built: 'built in ActionFlow', planned: 'planned' };

export const NodeTile = ({ node, name, readingLevel, tone, isFocused, isHidden, isDisabled, onSelect }: NodeTileProps) => {
  const { x, y, width, height, layout, state } = node;
  const isTechnical = readingLevel === 'technical';
  const note = isTechnical ? node.codeName ?? node.note : node.note;
  const isRow = layout === 'row';
  const textX = isRow ? x + 58 : x + width / 2;
  const nameY = isRow ? y + height / 2 + (note ? -3 : 6) : y + height / 2 + (note ? 18 : 28);

  const handleKeyDown = (event: KeyboardEvent) => {
    if (event.key !== 'Enter' && event.key !== ' ') return;
    event.preventDefault();
    event.stopPropagation();
    onSelect();
  };

  return (
    <g
      role="button"
      tabIndex={isHidden || isDisabled ? -1 : 0}
      aria-hidden={isHidden}
      aria-pressed={isFocused}
      aria-label={`${name}, ${stateNames[state]}`}
      className={classNames(
        cls.node, cls[state], tone && cls[`tone-${tone}`], isFocused && cls.focused, isHidden && cls.hidden,
      )}
      onClick={onSelect}
      onKeyDown={handleKeyDown}
    >
      <rect x={x} y={y} width={width} height={height} rx="8" className={cls.tile} />
      <path
        d={icons[node.id]}
        className={cls.icon}
        transform={isRow
          ? `translate(${x + 17} ${y + height / 2 - 14}) scale(1.17)`
          : `translate(${x + width / 2 - 15} ${y + height / 2 - (note ? 44 : 34)}) scale(1.25)`}
      />
      <text x={textX} y={nameY} textAnchor={isRow ? 'start' : 'middle'} className={cls.name}>{name}</text>
      {note && (
        <text
          x={textX}
          y={nameY + 21}
          textAnchor={isRow ? 'start' : 'middle'}
          className={classNames(cls.note, isTechnical && node.codeName && cls.code)}
        >
          {note}
        </text>
      )}
    </g>
  );
};
