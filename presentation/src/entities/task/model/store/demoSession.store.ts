import { create } from 'zustand';

interface DemoSessionState {
  /** Synthetic IDs, new for every run, so rehearsals never mix with the talk. */
  workspaceId: string;
  meetingId: string;
  /** A second company, used to show that data stays separate. */
  otherWorkspaceId: string;
}

interface DemoSessionActions {
  reset: () => void;
}

const createIds = (): DemoSessionState => ({
  workspaceId: crypto.randomUUID(),
  meetingId: crypto.randomUUID(),
  otherWorkspaceId: crypto.randomUUID(),
});

export const useDemoSessionStore = create<DemoSessionState & DemoSessionActions>()((set) => ({
  ...createIds(),
  reset: () => set(createIds()),
}));
