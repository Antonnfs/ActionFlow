import { QueryClient } from '@tanstack/react-query';

// No automatic retries: a hidden retry would make the live demo misleading.
export const queryClient = new QueryClient({
  defaultOptions: {
    queries: { retry: false, refetchOnWindowFocus: false },
    mutations: { retry: false },
  },
});
