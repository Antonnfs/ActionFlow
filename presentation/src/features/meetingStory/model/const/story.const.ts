export type StoryStage = 'meeting' | 'without' | 'with';

export const stages: { id: StoryStage; name: string; summary: string }[] = [
  { id: 'meeting', name: 'In the meeting', summary: 'Three things are agreed, and everyone nods.' },
  { id: 'without', name: 'A week later, without ActionFlow', summary: 'The agreement was only spoken, so every action raises a question.' },
  { id: 'with', name: 'A week later, with ActionFlow', summary: 'Each action has an owner, a deadline and a status. People see this once ActionFlow is connected to the app.' },
];

/** A made-up meeting. */
export const agreements = [
  {
    quote: 'I’ll send the pricing summary to the client.',
    role: 'Project lead',
    question: 'Is it done?',
    title: 'Send the pricing summary',
    status: 'Done',
    due: 'Due Tuesday',
  },
  {
    quote: 'Let’s book a follow-up with the design team.',
    role: 'Designer',
    question: 'By when?',
    title: 'Book a follow-up session',
    status: 'In progress',
    due: 'Due Friday',
  },
  {
    quote: 'We need feedback on the onboarding flow.',
    role: 'Product manager',
    question: 'Who does it?',
    title: 'Collect onboarding feedback',
    status: 'Waiting',
    due: 'Due next week',
  },
];
