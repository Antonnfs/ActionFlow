import { selectReadingLevel, useDeckStore } from '@entities/deck';
import { getTaskSql } from '@entities/task';
import { Button } from '@shared/ui/Button';
import { ScenarioPanel } from '@shared/ui/ScenarioPanel';

import { useFreeExploreRun } from '../lib/hooks/useFreeExploreRun';
import { describeAnswer } from '../lib/utils/describeAnswer.util';
import { operations } from '../model/const/operations.const';
import cls from './FreeExplorePanel.module.scss';

export const FreeExplorePanel = ({ className }: { className?: string }) => {
  const isTechnical = useDeckStore(selectReadingLevel) === 'technical';
  const {
    operation, selectOperation, tasks, task, selectTask, body, changeBody,
    version, changeVersion, canSend, send, isPlaying, answer,
  } = useFreeExploreRun();

  return (
    <ScenarioPanel
      className={className}
      label="Try any request"
      isTechnical={isTechnical}
      isPlaying={isPlaying}
      calls={answer ? [{ label: 'Call', exchange: answer.exchange, sql: getTaskSql(answer.exchange) }] : []}
      result={answer && describeAnswer(answer.operation, answer.exchange)}
      hint={canSend
        ? 'Change anything, also to something wrong. Use made-up data only.'
        : 'This workspace has no actions yet. Create one first.'}
      source={(
        <fieldset className={cls.form} disabled={isPlaying}>
          <legend className={cls.legend}>Request</legend>
          <div className={cls.operations}>
            {operations.map(({ id, name }) => (
              <button
                key={id}
                type="button"
                aria-pressed={operation.id === id}
                className={cls.operation}
                onClick={() => selectOperation(id)}
              >
                {name}
              </button>
            ))}
          </div>

          {operation.needsTask && (
            <div className={cls.fields}>
              <label className={cls.wide}>
                Action
                <select value={task?.id ?? ''} onChange={(event) => selectTask(event.target.value)}>
                  {tasks.length === 0 && <option value="">None yet</option>}
                  {tasks.map(({ id, title }) => <option key={id} value={id}>{title}</option>)}
                </select>
              </label>
              {operation.needsVersion && (
                <label>
                  Version
                  <input value={version} inputMode="numeric" onChange={(event) => changeVersion(event.target.value)} />
                </label>
              )}
            </div>
          )}

          {body !== undefined && (
            <label className={cls.body}>
              Content (JSON)
              <textarea value={body} spellCheck={false} onChange={(event) => changeBody(event.target.value)} />
            </label>
          )}
          {operation.id === 'list' && <p className={cls.note}>Returns the newest actions of this workspace.</p>}
        </fieldset>
      )}
      buttons={(
        <Button theme="signal" disabled={isPlaying || !canSend} onClick={() => void send()}>
          Send request
        </Button>
      )}
    />
  );
};
