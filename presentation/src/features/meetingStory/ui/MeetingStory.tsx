import { classNames } from '@shared/lib';
import { useState } from 'react';

import { agreements, stages, type StoryStage } from '../model/const/story.const';
import cls from './MeetingStory.module.scss';

export const MeetingStory = ({ className }: { className?: string }) => {
  const [stage, setStage] = useState<StoryStage>('meeting');
  const summary = stages.find(({ id }) => id === stage)?.summary;

  return (
    <section className={classNames(cls.story, className)} aria-label="Before and after ActionFlow">
      <div className={cls.stages} role="group" aria-label="Moment">
        {stages.map(({ id, name }) => (
          <button
            key={id}
            type="button"
            aria-pressed={stage === id}
            className={cls.stage}
            onClick={() => setStage(id)}
          >
            {name}
          </button>
        ))}
      </div>

      <ul className={cls.cards}>
        {agreements.map(({ quote, role, question, title, status, due }) => (
          <li key={quote} className={classNames(cls.card, cls[stage])}>
            {stage === 'with' ? (
              <>
                <strong>{title}</strong>
                <span>{role}</span>
                <span>{due}</span>
                <em>{status}</em>
              </>
            ) : (
              <>
                {stage === 'without' && <strong className={cls.question}>{question}</strong>}
                <q>{quote}</q>
                {stage === 'meeting' && <span>{role}</span>}
              </>
            )}
          </li>
        ))}
      </ul>

      <p className={cls.summary} aria-live="polite">{summary}</p>
    </section>
  );
};
