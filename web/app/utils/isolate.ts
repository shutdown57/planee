// String attributes cannot contain <bdi>. Avoid adding control characters to
// ordinary LTR names in English so their accessible labels remain predictable.
export function isolate(value: string): string {
  return document.documentElement.dir === 'rtl' || /[\p{Script=Arabic}\p{Script=Hebrew}]/u.test(value)
    ? '\u2068' + value + '\u2069'
    : value
}
