export type TaskStatus = 'pending' | 'in_progress' | 'completed' | 'cancelled';
export type TaskPriority = 'low' | 'normal' | 'high';
export type TaskSource = 'manual' | 'ai';

// Mirrors the Task schema in api/openapi.yaml.
export interface Task {
  id: string;
  workspace_id: string;
  meeting_id: string | null;
  title: string;
  description: string | null;
  assignee_id: string | null;
  status: TaskStatus;
  priority: TaskPriority;
  source: TaskSource;
  due_at: string | null;
  version: number;
  created_at: string;
  updated_at: string;
}

export interface CreateTaskBody {
  title: string;
  meeting_id?: string;
  source?: TaskSource;
  priority?: TaskPriority;
  due_at?: string;
}

export interface UpdateTaskBody {
  title?: string;
  priority?: TaskPriority;
  status?: TaskStatus;
  due_at?: string | null;
}

export interface TaskList {
  items: Task[];
  limit: number;
  offset: number;
  has_more: boolean;
  next_cursor: string | null;
}
