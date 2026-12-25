// A list stands there at once on the way back, as it was when one left it: only then is there a place to
// return to. What changed meanwhile follows.
import type { Data } from "@cell/app";

const were = new Map<string, unknown>();
export function stays<T>(name: () => string, d: Data<T>): Data<T> {
  const was = were.get(name()) as T | undefined;
  if (was) d.set(was);
  $effect(() => {
    if (d.value) were.set(name(), d.value);
  });
  return d;
}
