// Files someone puts beside their words: a photo of what broke, an invoice.
import { asFault, Fault } from "@cell/app/api";
import { lang, t } from "@cell/app/words";

type Put = { name: string; key: string; fault: string };
const SIDE = 2400; // enough to read a type plate on it

/** A photo leaves smaller, and without the place it was taken at. */
async function light(f: File): Promise<File> {
  if (!/^image\/(jpeg|png|webp|heic|heif)$/.test(f.type) || (f.type === "image/png" && f.size < 2 << 20)) return f;
  try {
    const p = await createImageBitmap(f, { imageOrientation: "from-image" });
    const k = Math.min(1, SIDE / Math.max(p.width, p.height));
    const c = document.createElement("canvas");
    c.width = Math.round(p.width * k);
    c.height = Math.round(p.height * k);
    c.getContext("2d")!.drawImage(p, 0, 0, c.width, c.height);
    const b = await new Promise<Blob | null>((done) => c.toBlob(done, "image/jpeg", 0.86));
    return b ? new File([b], f.name.replace(/\.\w+$/, "") + ".jpg", { type: "image/jpeg" }) : f;
  } catch {
    return f; // a kind of picture this browser cannot open goes as it is
  }
}

export class Files {
  list = $state<Put[]>([]);
  readonly busy = $derived(this.list.some((x) => !x.key && !x.fault));
  readonly keys = $derived(this.list.filter((x) => x.key).map((x) => x.key));

  add = async (files: Iterable<File> | null | undefined) => {
    for (const f of [...(files ?? [])].slice(0, 5 - this.list.length)) {
      const at = this.list.push({ name: f.name || t("Bild", "Picture"), key: "", fault: "" }) - 1;
      const x = this.list[at]!;
      void (async () => {
        try {
          const body = new FormData();
          const l = await light(f);
          body.append("file", l, l.name);
          const res = await fetch("/ask/api/file", { method: "POST", headers: { "Accept-Language": lang }, body }).catch(() => {
            throw new Fault({ error: t("Das Internet ist gerade weg.", "The internet is gone right now.") });
          });
          const out = await res.json().catch(() => ({ error: t("Das hat nicht geklappt.", "That did not work.") }));
          if (!res.ok) throw new Fault(out, res.status);
          x.key = out.key;
        } catch (e) {
          const w = asFault(e);
          x.fault = [w.message, w.next || w.detail].filter(Boolean).join(" ");
        }
      })();
    }
  };
  drop = (i: number) => this.list.splice(i, 1);
  clear = () => (this.list = []);
  /** Pictures in the clipboard come along; text goes where it always goes. */
  paste = (e: ClipboardEvent) => {
    const f = [...(e.clipboardData?.files ?? [])];
    if (f.length) (e.preventDefault(), void this.add(f));
  };
}
