import { classNames } from '@shared/lib';

import cls from './MapCaption.module.scss';

export const MapLegend = ({ className }: { className?: string }) => (
  <ul className={classNames(cls.legend, className)}>
    <li><i className={cls.existing} />Already in the product</li>
    <li><i className={cls.built} />Built in ActionFlow</li>
    <li><i className={cls.planned} />Planned</li>
  </ul>
);
