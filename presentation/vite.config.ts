import { fileURLToPath, URL } from 'node:url';

import react from '@vitejs/plugin-react-swc';
import { defineConfig, loadEnv } from 'vite';

const layers = ['core', 'app', 'widgets', 'features', 'entities', 'shared'];

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, process.cwd(), 'DEV_');
  const target = env.DEV_API_TARGET || 'http://localhost:8080';
  // Events and metrics have no local port of their own; the running presentation forwards them.
  const demoTarget = env.DEV_DEMO_TARGET || 'http://localhost:8082';
  const proxy = { '/v1': target, '/health': target, '/demo': demoTarget };

  return {
    plugins: [react()],
    resolve: {
      alias: Object.fromEntries(
        layers.map((layer) => [`@${layer}`, fileURLToPath(new URL(`./src/${layer}`, import.meta.url))]),
      ),
    },
    css: { modules: { localsConvention: 'dashes' } },
    // Same routes as nginx/default.conf.template: the API sends no CORS headers.
    server: { host: '127.0.0.1', port: 5173, proxy },
    preview: { host: '127.0.0.1', port: 4173, proxy },
  };
});
