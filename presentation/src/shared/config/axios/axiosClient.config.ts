import { envConfig } from '@shared/config/env/env.config';
import axios from 'axios';

/**
 * Deviates from the company template on purpose: no token interceptor and no
 * redirect on 401. Error responses are part of the story here, so every status
 * resolves and the slides show it.
 */
export const axiosClient = axios.create({
  baseURL: envConfig.API_BASE_URL,
  timeout: 8000,
  validateStatus: () => true,
});
