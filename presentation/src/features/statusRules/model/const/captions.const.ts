import type { JourneyPlan } from '@entities/journey';

type Captions = NonNullable<JourneyPlan['captions']>;

export const receiveCaption = {
  plain: 'ActionFlow takes in the new status and the version it applies to.',
  technical: 'PATCH with a strict JSON body and If-Match. A missing If-Match would be refused with 428.',
};

export const allowedCaptions: Captions = {
  check: {
    plain: 'It looks up the current status. This move is allowed.',
    technical: 'Service.Update() loads the task, compares versions, then Status.CanTransitionTo() returns true.',
  },
  save: {
    plain: 'It saves the new status and a history entry together.',
    technical: 'UPDATE … WHERE version = $3 and the outbox INSERT share one transaction.',
  },
  tasks: {
    plain: 'The action has its new status, and the history shows that it changed.',
    technical: 'version + 1 and one TaskUpdated event with {"fields":["status"]}. The new value is not in the event.',
  },
};

export const refusedCaptions: Captions = {
  check: {
    plain: 'It looks up the current status. The rules do not allow this move, so nothing changes.',
    technical: 'Status.CanTransitionTo() returns false: TransitionError becomes 409 invalid-transition. The version stays the same.',
  },
};
