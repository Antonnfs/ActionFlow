export const healthKeys = {
  base: ['health'],
  ready: () => [...healthKeys.base, 'ready'],
} as const;
