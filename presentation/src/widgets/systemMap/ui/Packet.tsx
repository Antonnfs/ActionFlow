import type { Tone } from '@entities/journey';
import { classNames, useReducedMotion } from '@shared/lib';
import { useEffect, useRef } from 'react';

import cls from './SystemMap.module.scss';

interface PacketProps {
  d: string;
  isReverse: boolean;
  isLost: boolean;
  durationMs: number;
  tone: Tone;
  /** Letter inside the dot when two packets travel together. */
  label?: string;
  /** Moves the packet off the line so a pair stays readable. */
  offset: number;
}

const ease = (t: number) => (t < 0.5 ? 2 * t * t : 1 - (2 - 2 * t) ** 2 / 2);

/** A dot that travels along one link and leaves a lit trail behind it. */
export const Packet = ({ d, isReverse, isLost, durationMs, tone, label, offset }: PacketProps) => {
  const pathRef = useRef<SVGPathElement>(null);
  const dotRef = useRef<SVGGElement>(null);
  const isReduced = useReducedMotion();

  useEffect(() => {
    const path = pathRef.current;
    const dot = dotRef.current;
    if (!path || !dot) return undefined;

    const length = path.getTotalLength();
    const reach = isLost ? 0.55 : 1;
    const startedAt = performance.now();
    let frame = 0;

    const draw = (progress: number) => {
      const distance = length * (isReverse ? 1 - progress * reach : progress * reach);
      const point = path.getPointAtLength(distance);
      dot.setAttribute('transform', `translate(${point.x} ${point.y})`);
      path.style.strokeDasharray = `${length} ${length}`;
      path.style.strokeDashoffset = String(isReverse ? -distance : length - distance);
    };

    const tick = (now: number) => {
      const progress = Math.min(1, Math.max(0, (now - startedAt) / durationMs));
      // A lost packet stops early and stays there, crossed out.
      draw(ease(isLost ? Math.min(1, progress * 2) : progress));
      if (progress < 1) frame = requestAnimationFrame(tick);
    };

    if (isReduced) draw(1);
    else tick(startedAt);

    return () => cancelAnimationFrame(frame);
  }, [d, durationMs, isLost, isReduced, isReverse]);

  return (
    <g className={cls[`tone-${isLost ? 'fail' : tone}`]} transform={`translate(0 ${offset})`}>
      <path ref={pathRef} d={d} className={cls.trail} />
      <g ref={dotRef}>
        <circle r={label || isLost ? 12 : 8} className={cls.dot} />
        {label && <text y="5" textAnchor="middle" className={cls.dotLabel}>{label}</text>}
        {isLost && <path d="M-4 -4 L4 4 M4 -4 L-4 4" className={classNames(cls.icon, cls.cross)} />}
      </g>
    </g>
  );
};
