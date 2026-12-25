// A call one of us made: how it went is noted, and the line of news says when it is back.
import { lastAct, onDay, t, tell } from "@cell/app";
import { api, backAt, type Request } from "./api.ts";

export async function rang(r: Pick<Request, "id" | "name">, reached: boolean, text = "", write = false) {
  const x = await api.noteCall({ request: r.id, reached, text: text.trim() || undefined, write: write || undefined }), act = lastAct() || undefined;
  return () =>
    tell(
      !reached
        ? `${backAt(x.back!)}.`
        : write
          ? t("Notiert. Ich schreibe auf, was ihr besprochen habt, und zeige es dir vorher.", "Noted. I write down what you said, and show it to you first.")
          : x.back
            ? t(`Notiert. Kommt ${onDay(x.back)} wieder.`, `Noted. Comes back ${onDay(x.back)}.`)
            : t("Notiert. Damit ist es erledigt.", "Noted. That settles it."),
      { act },
    );
}
