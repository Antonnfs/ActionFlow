import { classNames } from '@shared/lib';

import { decisions } from '../model/const/decisions.const';
import { selectAgreedIds, selectToggleDecision } from '../model/selectors/decisions.selectors';
import { useDecisionsStore } from '../model/store/decisions.store';
import cls from './DecisionsPanel.module.scss';

export const DecisionsPanel = ({ className }: { className?: string }) => {
  const agreedIds = useDecisionsStore(selectAgreedIds);
  const toggle = useDecisionsStore(selectToggleDecision);

  return (
    <ul className={classNames(cls.decisions, className)}>
      {decisions.map(({ id, owner, question, detail }) => {
        const isAgreed = agreedIds.includes(id);
        return (
          <li key={id} className={classNames(cls.decision, isAgreed && cls.agreed)}>
            <span className={cls.owner}>{owner}</span>
            <div>
              <h2>{question}</h2>
              <p>{detail}</p>
            </div>
            <button type="button" aria-pressed={isAgreed} aria-label={`Agreed: ${question}`} onClick={() => toggle(id)}>
              {isAgreed ? 'Agreed' : 'Mark as agreed'}
            </button>
          </li>
        );
      })}
    </ul>
  );
};
