export type VisitorId = 'owner' | 'other' | 'unknown';

export const visitors: { id: VisitorId; name: string; button: string }[] = [
  { id: 'owner', name: 'Company A, which owns the action', button: 'Company A' },
  { id: 'other', name: 'Company B, a different customer', button: 'Company B' },
  { id: 'unknown', name: 'Someone who does not say who they are', button: 'No company' },
];
