import { request } from '@shared/api/request';
import { endpoints } from '@shared/const/endpoints.const';

export const healthApi = {
  ready: () => request<{ status: 'ok' }>({ method: 'GET', url: endpoints.READY }),
};
