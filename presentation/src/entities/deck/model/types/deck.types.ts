export type SlideId
  = | 'cover'
    | 'system-map'
    | 'create-action'
    | 'safe-retry'
    | 'concurrent-edit'
    | 'status-rules'
    | 'company-access'
    | 'change-history';

/** Plain language for everyone, technical for engineers. Same slide, same data. */
export type ReadingLevel = 'plain' | 'technical';
