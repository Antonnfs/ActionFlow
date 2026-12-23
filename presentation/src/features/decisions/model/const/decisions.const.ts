export interface Decision {
  id: string;
  owner: string;
  question: string;
  detail: string;
}

export const decisions: Decision[] = [
  {
    id: 'connect',
    owner: 'Product Owner',
    question: 'Do we connect ActionFlow to the product?',
    detail: 'The first step is the PHP monolith. Users notice a change only when the React screens follow.',
  },
  {
    id: 'identity',
    owner: 'Tech Lead',
    question: 'How does the product prove who is asking?',
    detail: 'ActionFlow needs a verified company and person with every request. This comes before any real data.',
  },
  {
    id: 'retention',
    owner: 'Data-protection owner',
    question: 'Are 30 and 90 days right?',
    detail: 'Retry notes contain the text of the action and stay for 30 days. History has no text and stays for 90.',
  },
];
