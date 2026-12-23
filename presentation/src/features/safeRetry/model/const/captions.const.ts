import type { JourneyPlan } from '@entities/journey';

type Captions = NonNullable<JourneyPlan['captions']>;

export const replayCaptions: Captions = {
  save: {
    plain: 'Before saving, it looks for a note about this exact request.',
    technical: 'INSERT … ON CONFLICT DO NOTHING adds 0 rows, because the key is already reserved.',
  },
  keys: {
    plain: 'The note is there, so it returns the first answer and saves nothing new.',
    technical: 'Same request hash: the stored snapshot is returned as 201 with Idempotent-Replayed: true. No task, no event.',
  },
};

export const changedCaptions: Captions = {
  save: replayCaptions.save,
  keys: {
    plain: 'The note belongs to a different action, so the request is refused instead of guessed at.',
    technical: 'The key exists with another request hash: ErrIdempotencyConflict becomes 409 idempotency-key-conflict.',
  },
};
