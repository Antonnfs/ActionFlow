import type { Caption } from '@entities/journey';

export const raceCaptions: Record<'receive' | 'check' | 'save' | 'tasks', Caption> = {
  receive: {
    plain: 'Both changes arrive at the same time. Each says which version the person was looking at.',
    technical: 'Two parallel PATCH requests, both with If-Match: "1" from the same ETag.',
  },
  check: {
    plain: 'Both changes are fine on their own.',
    technical: 'Service.Update() validates the patch, reads the task and compares its version. This check is only an early exit.',
  },
  save: {
    plain: 'Only the first one is accepted. The second person was looking at an old version.',
    technical: 'UPDATE … WHERE version = 1 matches once. The 412 comes from here or from the earlier check; the API does not say which.',
  },
  tasks: {
    plain: 'The first change is saved and noted in the history. Nothing was overwritten.',
    technical: 'The winner sets version 2 and adds a TaskUpdated event in the same transaction. The refused PATCH writes nothing.',
  },
};

export const retryCaptions: Record<'receive' | 'check' | 'save' | 'tasks', Caption> = {
  receive: {
    plain: 'The person has reloaded the action and sends the change again.',
    technical: 'A GET returned the current ETag, so this PATCH sends If-Match: "2".',
  },
  check: {
    plain: 'This time the version is the current one.',
    technical: 'Expected and stored version match, and the patch is valid.',
  },
  save: {
    plain: 'It saves the change and a history entry together.',
    technical: 'UPDATE … WHERE version = 2 matches one row and returns version 3.',
  },
  tasks: {
    plain: 'Both changes are now in the same action.',
    technical: 'Only submitted fields change, so the other person’s edit is kept.',
  },
};
