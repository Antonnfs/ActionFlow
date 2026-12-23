import { selectReadingLevel, useDeckStore } from '@entities/deck';
import {
  type NodeId,
  selectFocusedNode,
  selectFocusNode,
  selectLeg,
  selectLegIndex,
  selectReached,
  useJourneyStore,
} from '@entities/journey';
import { classNames } from '@shared/lib';

import { links, type MapLink } from '../model/const/links.const';
import { nodes, serviceNodeIds } from '../model/const/nodes.const';
import { NodeTile } from './NodeTile';
import { Packet } from './Packet';
import cls from './SystemMap.module.scss';

export type MapView = 'cover' | 'overview' | 'service' | 'hidden';
export type NodeNames = Partial<Record<NodeId, string>>;

const linkById = Object.fromEntries(links.map((link) => [link.id, link]));

interface SystemMapProps {
  view: MapView;
  /** Other names for parts that play a different role on this slide. */
  nodeNames?: NodeNames;
}

export const SystemMap = ({ view, nodeNames = {} }: SystemMapProps) => {
  const readingLevel = useDeckStore(selectReadingLevel);
  const leg = useJourneyStore(selectLeg);
  const legIndex = useJourneyStore(selectLegIndex);
  const reached = useJourneyStore(selectReached);
  const focusedNode = useJourneyStore(selectFocusedNode);
  const focusNode = useJourneyStore(selectFocusNode);
  // The cover is a close-up too, but only as a picture.
  const isService = view !== 'overview';
  const isInteractive = view === 'overview' || view === 'service';
  const getPath = ({ d, serviceD }: MapLink) => (isService && serviceD) || d;

  return (
    <svg className={classNames(cls.map, !isInteractive && cls.picture, view === 'hidden' && cls.hidden)} aria-hidden={!isInteractive} viewBox="0 0 1600 900" role="group" aria-label="ActionFlow system map">
      <g className={classNames(cls.camera, cls[view === 'hidden' ? 'overview' : view])}>
        <rect x="560" y="235" width="450" height="415" rx="14" className={cls.frame} />
        <text x="580" y="285" className={cls.frameName}>ActionFlow</text>
        <rect x="1090" y="235" width="220" height="415" rx="14" className={cls.frame} />
        <text x="1106" y="285" className={cls.frameName}>
          {readingLevel === 'technical' ? 'PostgreSQL' : 'Storage'}
        </text>

        {links.map((link) => (
          <path
            key={link.id}
            d={getPath(link)}
            className={classNames(
              cls.link,
              link.isPlanned && !(isService && link.isInService) && cls.plannedLink,
              isService && !link.isInService && cls.hidden,
            )}
          />
        ))}

        {leg?.links.flatMap((id) => (leg.lanes ?? [{ label: undefined, tone: leg.tone ?? 'signal' }]).map((lane, index, lanes) => (
          <Packet
            key={`${legIndex}-${id}-${lane.label ?? ''}`}
            d={linkById[id].packetD ?? getPath(linkById[id])}
            isReverse={Boolean(leg.reverse)}
            durationMs={leg.travelMs}
            isLost={Boolean(leg.isLost)}
            tone={lane.tone}
            label={lane.label}
            offset={lanes.length > 1 ? index * 26 - 13 : 0}
          />
        )))}

        {nodes.map((node) => (
          <NodeTile
            key={node.id}
            node={node}
            name={nodeNames[node.id] ?? node.name}
            readingLevel={readingLevel}
            tone={reached[node.id]}
            isFocused={focusedNode === node.id}
            isDisabled={!isInteractive}
            isHidden={isService && !serviceNodeIds.includes(node.id)}
            onSelect={() => focusNode(node.id)}
          />
        ))}
      </g>
    </svg>
  );
};
