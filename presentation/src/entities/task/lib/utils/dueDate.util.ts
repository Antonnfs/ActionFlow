export const getDueDate = (days: number) => {
  const date = new Date();
  date.setDate(date.getDate() + days);
  date.setHours(17, 0, 0, 0);
  return date;
};

export const formatDueDate = (date: Date) => date.toLocaleDateString('en-GB', {
  weekday: 'short', day: 'numeric', month: 'short',
});
