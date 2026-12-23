export const taskKeys = {
  base: ['task'],
  meetingTasks: (workspaceId: string, meetingId: string) => [...taskKeys.base, 'meeting', workspaceId, meetingId],
  byId: (workspaceId: string, id: string) => [...taskKeys.base, 'id', workspaceId, id],
  latest: (workspaceId: string) => [...taskKeys.base, 'latest', workspaceId],
} as const;
