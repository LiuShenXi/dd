// Blank is handled separately by the editor and hides the line on the homepage.
export function isValidHomeFullUseRate(value: unknown): value is string {
  return typeof value === 'string' &&
    /^(?:0|[1-9]\d{0,2})(?:\.\d{1,6})?$/.test(value) &&
    Number(value) > 0
}
