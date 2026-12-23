export type SlideId
  = | 'cover'
    | 'after-the-meeting'
    | 'system-map'
    | 'create-action'
    | 'safe-retry'
    | 'concurrent-edit'
    | 'status-rules'
    | 'company-access'
    | 'change-history'
    | 'production-gaps'
    | 'next-steps'
    | 'decisions'
    | 'free-explore';

/** Plain language for everyone, technical for engineers. Same slide, same data. */
export type ReadingLevel = 'plain' | 'technical';
