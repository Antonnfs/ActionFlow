/** Totals since the service started, for all workspaces. */
export interface ServiceNumbers {
  requests: number;
  averageMs: number;
  conflicts: number;
  replays: number;
}
