import { DeckShell } from '@widgets/deckShell';

import cls from './PresentationPage.module.scss';

const ignoreNewRun = () => undefined;

export const PresentationPage = () => (
  <DeckShell onNewRun={ignoreNewRun}>
    <main>
      <header className={cls.header}>
        <h1>ActionFlow keeps what a meeting agreed</h1>
      </header>
    </main>
  </DeckShell>
);
