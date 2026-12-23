import type { SlideId } from '@entities/deck';
import type { MapView, NodeNames } from '@widgets/systemMap';
import type { ComponentType } from 'react';

/**
 * cover and full use the whole stage, overview shows the whole map, steps adds a
 * row below it, and service puts a panel next to the close-up.
 */
export type SlideLayout = 'cover' | 'full' | 'overview' | 'steps' | 'service';

export const layoutViews: Record<SlideLayout, MapView> = {
  cover: 'cover', full: 'hidden', overview: 'overview', steps: 'overview', service: 'service',
};

interface SlideContent {
  /** The cover brings its own heading. */
  title?: string;
  lead?: string;
  layout: SlideLayout;
  /** Shown until a part of the map is explained. */
  hint?: string;
  Panel?: ComponentType<{ className?: string }>;
  nodeNames?: NodeNames;
}

export const slideContent: Record<SlideId, SlideContent> = {
  'system-map': {
    title: 'ActionFlow keeps what a meeting agreed',
    lead: 'A separate service that stores and tracks agreed actions, next to the product you already have.',
    layout: 'overview',
    hint: 'Select any part to see what it does.',
  },
};
