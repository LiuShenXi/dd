const receiptTimeOptions: Intl.DateTimeFormatOptions = {
  timeZone: 'Asia/Shanghai', year: 'numeric', month: '2-digit', day: '2-digit',
  hour: '2-digit', minute: '2-digit', second: '2-digit', hourCycle: 'h23'
}
const receiptTimeFormats = {
  zh: new Intl.DateTimeFormat('zh-CN', receiptTimeOptions),
  en: new Intl.DateTimeFormat('en-GB', receiptTimeOptions)
}

export function formatReceiptTime(value: string, locale: string): string {
  return receiptTimeFormats[locale === 'zh' ? 'zh' : 'en'].format(new Date(value))
}

export function isCarpoolBuyURL(text: string): boolean {
  if (new TextEncoder().encode(text).length > 2048 || !/^https:\/\/[^/]/i.test(text) || /[\s\\]/.test(text)) return false
  try {
    const url = new URL(text)
    const secret = /token|password|passwd|secret|api[_-]?key|authorization/i
    return !url.username && !url.password && ![...url.searchParams.keys()].some(key => secret.test(key))
      && !secret.test(decodeURIComponent(url.hash))
  } catch {
    return false
  }
}
