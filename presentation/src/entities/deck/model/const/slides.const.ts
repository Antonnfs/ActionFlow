import type { SlideId } from '../types/deck.types';

export const slides: { id: SlideId; name: string }[] = [
  { id: 'cover', name: 'Title' },
  { id: 'after-the-meeting', name: 'After the meeting' },
  { id: 'system-map', name: 'Where ActionFlow fits' },
  { id: 'create-action', name: 'AI creates an action' },
  { id: 'safe-retry', name: 'The connection drops' },
  { id: 'concurrent-edit', name: 'Two people edit at once' },
  { id: 'status-rules', name: 'Status rules' },
  { id: 'company-access', name: 'Another company looks' },
  { id: 'change-history', name: 'History and numbers' },
  { id: 'production-gaps', name: 'Not ready for production yet' },
  { id: 'next-steps', name: 'Next steps' },
  { id: 'decisions', name: 'Decisions' },
  { id: 'free-explore', name: 'Try any request' },
];
