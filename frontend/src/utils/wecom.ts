// WeCom (企业微信) client detection. Its built-in browser sends a "wxwork" UA token.
export function isInWeComClient(): boolean {
  return /wxwork/i.test(navigator.userAgent)
}
