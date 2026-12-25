export const contains = (text: string, words: string) =>
  text.toLocaleLowerCase().includes(words.toLocaleLowerCase());
