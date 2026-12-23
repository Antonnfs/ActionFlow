export const historyKeys = {
  base: ['history'],
  byTask: (workspaceId: string, taskId: string) => [...historyKeys.base, workspaceId, taskId],
} as const;
