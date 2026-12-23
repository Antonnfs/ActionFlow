import '@core/styles/index.scss';

import { PresentationPage } from '@app/presentationPage';
import { ErrorBoundary } from '@core/providers/errorBoundary';
import { ReactQueryProvider } from '@core/providers/reactQueryProvider';
import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <ErrorBoundary>
      <ReactQueryProvider>
        <PresentationPage />
      </ReactQueryProvider>
    </ErrorBoundary>
  </StrictMode>,
);
