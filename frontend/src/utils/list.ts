import i18n from 'i18next'

/**
 * A list shown inside one sentence, joined the way the reader's language joins lists: 、 in Chinese,
 * ", " in English. A hard-coded 、 reads as a typo in the English UI, and a hard-coded ", " reads as
 * a sentence that was never finished in Chinese.
 *
 * The language is fixed for the life of the page (see `i18n.ts`: detected at boot, changed only by a
 * reload), so reading it here cannot leave a rendered list in the language the reader has left.
 */
export function listJoin(items: readonly (string | number)[]): string {
  return items.join(String(i18n.t('common.label.listSeparator')))
}
