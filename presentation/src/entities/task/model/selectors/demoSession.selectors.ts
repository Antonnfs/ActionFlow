import type { useDemoSessionStore } from '../store/demoSession.store';

type State = ReturnType<typeof useDemoSessionStore.getState>;

export const selectWorkspaceId = (state: State) => state.workspaceId;
export const selectMeetingId = (state: State) => state.meetingId;
export const selectOtherWorkspaceId = (state: State) => state.otherWorkspaceId;
export const selectResetSession = (state: State) => state.reset;
