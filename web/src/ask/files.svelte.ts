// Files someone puts beside their words: a photo of what broke, an invoice.
import { asFault, Fault } from "@cell/app/api";
import { lang, t } from "@cell/app/words";

type Put = { name: string; key: string; fault: string; /** What to send once more: the way was cut, the file is fine. */ again?: File };
const MOST = 5, BIG = 10 << 20; // as the server takes them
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
  /** What there was no room for. */
  over = $state(0);
  /** What just happened, for who does not see it. */
  said = $state("");
  readonly busy = $derived(this.list.some((x) => !x.key && !x.fault));
  readonly keys = $derived(this.list.filter((x) => x.key).map((x) => x.key));
  /** Those that would stay behind. */
  readonly bad = $derived(this.list.filter((x) => x.fault));

  add = async (files: Iterable<File> | null | undefined) => {
    const l = [...(files ?? [])], room = MOST - this.list.length;
    this.over = Math.max(0, l.length - room);
    for (const f of l.slice(0, room)) {
      this.list.push({ name: f.name || t("Bild", "Picture"), key: "", fault: "" });
      void this.put(this.list.at(-1)!, f);
    }
  };
  private put = async (x: Put, f: File) => {
    x.fault = "";
    x.again = undefined;
    try {
      const l = await light(f);
      if (l.size > BIG) throw new Fault({ error: t(`Zu groß: ${Math.ceil(l.size / (1 << 20))} MB, bis 10 MB gehen.`, `Too big: ${Math.ceil(l.size / (1 << 20))} MB, up to 10 MB work.`), next: t("Ein kürzeres Video oder ein Foto davon genügt meist.", "A shorter film or a photo of it is mostly enough.") });
      const body = new FormData();
      body.append("file", l, l.name);
      const res = await fetch("/ask/api/file", { method: "POST", headers: { "Accept-Language": lang }, body }).catch(() => {
        x.again = f;
        throw new Fault({ error: t("Noch nicht da, das Internet ist gerade weg.", "Not here yet, the internet is gone right now.") });
      });
      const out = await res.json().catch(() => ({ error: t("Das hat nicht geklappt.", "That did not work.") }));
      if (!res.ok) {
        if (res.status >= 500 && res.status !== 507) x.again = f;
        throw new Fault(out, res.status);
      }
      x.key = out.key;
      this.said = t(`${x.name} ist dabei.`, `${x.name} is with it.`);
    } catch (e) {
      const w = asFault(e);
      x.fault = [w.message, w.next || w.detail].filter(Boolean).join(" ");
      this.said = `${x.name}: ${x.fault}`;
    }
  };
  /** Sends once more what only the connection kept back. */
  again = () => Promise.all(this.list.filter((x) => x.again).map((x) => this.put(x, x.again!)));
  drop = (i: number) => {
    const [x] = this.list.splice(i, 1);
    this.over = 0;
    if (x) this.said = t(`${x.name} ist weg.`, `${x.name} is gone.`);
  };
  /** Takes away those that went, or all of them. */
  clear = (keys?: string[]) => {
    this.list = keys ? this.list.filter((x) => !keys.includes(x.key)) : [];
    this.over = 0;
  };
  /** Pictures in the clipboard come along; text goes where it always goes. */
  paste = (e: ClipboardEvent) => {
    const f = [...(e.clipboardData?.files ?? [])];
    if (f.length) (e.preventDefault(), void this.add(f));
  };
}
