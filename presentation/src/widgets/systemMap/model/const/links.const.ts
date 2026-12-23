import type { LinkId } from '@entities/journey';

export interface MapLink {
  id: LinkId;
  d: string;
  /** Path in the close-up, when it starts somewhere else. */
  serviceD?: string;
  /** Path of the packet, when the drawn line ends in another line. */
  packetD?: string;
  isPlanned?: boolean;
  /** Visible in the close-up of the service. */
  isInService?: boolean;
}

export const links: MapLink[] = [
  { id: 'meeting-notetaker', d: 'M210 395 H270' },
  { id: 'react-php', d: 'M210 570 H270' },
  { id: 'php-receive', d: 'M470 570 H505 Q520 570 520 555 V395', packetD: 'M470 570 H505 Q520 570 520 555 V410 Q520 395 535 395 H580', isPlanned: true },
  // Planned for the notetaker; in the close-up this presentation is the caller, so it is real there.
  { id: 'caller-receive', d: 'M470 395 H580', serviceD: 'M492 395 H580', isPlanned: true, isInService: true },
  { id: 'receive-check', d: 'M698 395 H726', isInService: true },
  { id: 'check-save', d: 'M844 395 H872', isInService: true },
  { id: 'receive-metrics', d: 'M639 470 V545', isInService: true },
  { id: 'save-tasks', d: 'M990 395 H1035 Q1050 395 1050 380 V367 Q1050 352 1065 352 H1106', isInService: true },
  { id: 'save-keys', d: 'M990 395 H1035 Q1050 395 1050 410 V448 Q1050 463 1065 463 H1106', isInService: true },
  { id: 'save-events', d: 'M990 395 H1035 Q1050 395 1050 410 V559 Q1050 574 1065 574 H1106', isInService: true },
  { id: 'events-consumers', d: 'M1294 574 H1390', isPlanned: true },
];
