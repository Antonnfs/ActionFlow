export const envConfig = {
  /** Empty means "same origin": nginx (or the Vite dev server) forwards to the API. */
  API_BASE_URL: import.meta.env.VITE_API_BASE_URL ?? '',
} as const;
