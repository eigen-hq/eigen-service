// What someone typed and has not sent yet. A customer walks in, one looks something up: it is still there
// when they come back. It lives only in this open page, and goes with what it was for.
const kept = new Map<string, unknown>();
export const unsent = {
  get: <T>(key: string) => kept.get(key) as T | undefined,
  put: (key: string, x: unknown) => void kept.set(key, x),
  drop: (key: string) => void kept.delete(key),
};
