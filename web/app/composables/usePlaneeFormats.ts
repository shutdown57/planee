export function usePlaneeFormats() {
  const { d } = useI18n()
  return {
    dateLabel: (value: string) => d(new Date(value), 'date'),
    timestampLabel: (value: string) => d(new Date(value), 'timestamp'),
  }
}
