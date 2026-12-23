import type { SlideId } from '@entities/deck';
import { ChangeHistoryPanel } from '@features/changeHistory';
import { CompanyAccessPanel } from '@features/companyAccess';
import { ConcurrentEditPanel } from '@features/concurrentEdit';
import { CoverIntro } from '@features/coverIntro';
import { CreateActionPanel } from '@features/createAction';
import { DecisionsPanel } from '@features/decisions';
import { FreeExplorePanel } from '@features/freeExplore';
import { MeetingStory } from '@features/meetingStory';
import { NextStepsPanel } from '@features/nextSteps';
import { ProductionGapsPanel } from '@features/productionGaps';
import { SafeRetryPanel } from '@features/safeRetry';
import { StatusRulesPanel } from '@features/statusRules';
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

const stepHint = 'Each step is explained here. Afterwards, select a step to read it again.';

export const slideContent: Record<SlideId, SlideContent> = {
  'cover': { layout: 'cover', Panel: CoverIntro },
  'after-the-meeting': {
    title: 'After the meeting, agreements can get lost',
    lead: 'An example meeting, before and after ActionFlow.',
    layout: 'full',
    Panel: MeetingStory,
  },
  'system-map': {
    title: 'ActionFlow keeps what a meeting agreed',
    lead: 'A separate service that stores and tracks agreed actions, next to the product you already have.',
    layout: 'overview',
    hint: 'Select any part to see what it does.',
  },
  'create-action': {
    title: 'An agreed action becomes a saved one',
    lead: 'Pick an action, send it, and follow it through the real service.',
    layout: 'service',
    hint: stepHint,
    Panel: CreateActionPanel,
  },
  'safe-retry': {
    title: 'Sending twice still saves once',
    lead: 'The connection drops before the answer arrives, so the sender has to try again.',
    layout: 'service',
    hint: stepHint,
    Panel: SafeRetryPanel,
  },
  'concurrent-edit': {
    title: 'Two people edit, nobody loses work',
    lead: 'Both opened the same version and save at the same moment.',
    layout: 'service',
    hint: stepHint,
    Panel: ConcurrentEditPanel,
  },
  'status-rules': {
    title: 'A finished action stays finished',
    lead: 'ActionFlow knows which status can follow which, and refuses the rest.',
    layout: 'service',
    hint: stepHint,
    Panel: StatusRulesPanel,
  },
  'company-access': {
    title: 'One company cannot open another’s actions',
    lead: 'Every search is limited to the company that is asking. Checking who is asking comes with real login, later.',
    layout: 'service',
    hint: stepHint,
    Panel: CompanyAccessPanel,
    nodeNames: { save: 'Find' },
  },
  'change-history': {
    title: 'Every change leaves a trace',
    lead: 'What happened to an action, and how the service is doing.',
    layout: 'service',
    hint: stepHint,
    Panel: ChangeHistoryPanel,
  },
  'production-gaps': {
    title: 'What is still missing for real use',
    lead: 'This is a working prototype. These five points come before real customers and real data.',
    layout: 'service',
    hint: 'Select a point to see where it belongs.',
    Panel: ProductionGapsPanel,
  },
  'next-steps': {
    title: 'Four steps into the product',
    lead: 'A proposed order. Each step can be checked before the next one starts.',
    layout: 'steps',
    hint: 'Select a step to see which connection it adds.',
    Panel: NextStepsPanel,
  },
  'decisions': {
    title: 'What we need from you',
    lead: 'Three decisions let the first step begin.',
    layout: 'full',
    Panel: DecisionsPanel,
  },
  'free-explore': {
    title: 'Try any request yourself',
    lead: 'The real service answers, whatever you send.',
    layout: 'service',
    hint: stepHint,
    Panel: FreeExplorePanel,
  },
};
