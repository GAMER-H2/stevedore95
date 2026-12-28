/** Finds what the server says with values in it: the pattern is a text such as "there is no folder {0}". */
export const matcher = (pattern: string) =>
  new RegExp('^' + pattern.replace(/[.*+?^$()|[\]\\]/g, '\\$&').replace(/\{\d\}/g, '([\\s\\S]*?)') + '$', 'i')
