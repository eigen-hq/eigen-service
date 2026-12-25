// Two requests about the same matter become one. What was just joined can be parted again right there.
import { t, tell, wrong } from "@cell/app";
import { api } from "./api.ts";

export async function join(a: number, b: number) {
  const r = await api.joinRequests({ request: a, with: b });
  tell(r.state === "working" ? t("Zusammengelegt. Ich schreibe eine Antwort auf beides.", "Joined. I am writing one answer to both.") : t("Zusammengelegt.", "Joined."), {
    button: { label: t("Doch trennen", "Part them again"), press: () => void part(r.id === a ? b : a).catch(wrong) },
  });
  return r;
}

export async function part(request: number) {
  const r = await api.partRequests({ request });
  tell(t("Wieder getrennt. Jede bekommt ihre eigene Antwort.", "Parted again. Each gets an answer of its own."));
  return r;
}
