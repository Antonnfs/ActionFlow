export type SlideId
  = | 'system-map'
    | 'create-action'
    | 'safe-retry'
    | 'concurrent-edit'
    | 'status-rules'
    | 'company-access';

/** Plain language for everyone, technical for engineers. Same slide, same data. */
export type ReadingLevel = 'plain' | 'technical';
