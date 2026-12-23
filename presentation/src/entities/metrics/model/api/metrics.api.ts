import { request } from '@shared/api/request';
import { endpoints } from '@shared/const/endpoints.const';

export const metricsApi = {
  read: () => request<string>({ method: 'GET', url: endpoints.DEMO_METRICS, isText: true }),
};
