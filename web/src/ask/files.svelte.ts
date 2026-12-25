// Files someone puts beside their words: a photo of what broke, an invoice. They go up at once, while one
// still writes, and nothing leaves without them unless that was said.
import { Fault } from "@cell/app/api";
import { asFault, fromServer } from "./net.ts";
import { asks, t } from "./words.ts";

type Put = {
  name: string;
  key: string;
  fault: string;
  /** How much of it is up, 0 to 1. */
  part: number;
  /** A small look at a picture. */
  look?: string;
  /** What to send once more: the way was cut, the file is fine. */
  again?: File;
  /** They said it may stay behind. */
  spare?: boolean;
  done?: Promise<void>;
  stop?: () => void;
};
const MOST = 5, BIG = 10 << 20; // as the server takes them
const SIDE = 2400; // enough to read a type plate on it
const STILL = 45_000; // so long nothing moves, and the way is gone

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

/** fetch does not say how far it is. */
function up(x: Put, f: File): Promise<{ status: number; out: { key?: string; error?: string } }> {
  return new Promise((done, gone) => {
    const r = new XMLHttpRequest(), body = new FormData();
    let still = setTimeout(() => r.abort(), STILL);
    r.open("POST", "/ask/api/file");
    r.setRequestHeader("Accept-Language", asks);
    r.upload.onprogress = (e) => {
      clearTimeout(still);
      still = setTimeout(() => r.abort(), STILL);
      if (e.lengthComputable) x.part = e.loaded / e.total;
    };
    r.onloadend = () => {
      clearTimeout(still);
      if (!r.status) return gone(new Error("away"));
      try {
        done({ status: r.status, out: JSON.parse(r.responseText) });
      } catch {
        done({ status: r.status, out: { error: t("Das hat nicht geklappt.", "That did not work.") } });
      }
    };
    x.stop = () => r.abort();
    body.append("file", f, f.name);
    r.send(body);
  });
}

export class Files {
  list = $state<Put[]>([]);
  /** What there was no room for. */
  over = $state(0);
  /** What just happened, for who does not see it. */
  said = $state("");
  readonly busy = $derived(this.list.some((x) => !x.key && !x.fault));
  readonly keys = $derived(this.list.filter((x) => x.key).map((x) => x.key));
  /** Those that would stay behind without anyone having said so. */
  readonly bad = $derived(this.list.filter((x) => x.fault && !x.spare));
  /** Only the connection keeps them. */
  readonly cut = $derived(this.bad.length > 0 && this.bad.every((x) => x.again));
  /** Waiting does not help: one cannot go at all. */
  readonly stays = $derived(this.bad.some((x) => !x.again));
  /** How far those on their way are, in percent. */
  readonly part = $derived.by(() => {
    const l = this.list.filter((x) => !x.key && !x.fault);
    return l.length ? Math.floor((100 * l.reduce((n, x) => n + x.part, 0)) / l.length) : 100;
  });

  constructor(had: { name: string; key: string }[] = []) {
    this.list = had.map((x) => ({ ...x, fault: "", part: 1 }));
  }

  add = (files: Iterable<File> | null | undefined) => {
    const l = [...(files ?? [])], room = MOST - this.list.length;
    this.over = Math.max(0, l.length - room);
    for (const f of l.slice(0, room)) {
      this.list.push({ name: f.name || t("Bild", "Picture"), key: "", fault: "", part: 0 });
      const x = this.list.at(-1)!;
      x.done = this.put(x, f);
    }
  };
  private put = async (x: Put, f: File) => {
    x.fault = "";
    x.again = undefined;
    x.part = 0;
    try {
      const l = await light(f);
      if (l.type.startsWith("image/") && !x.look && this.list.includes(x)) x.look = URL.createObjectURL(l);
      if (l.size > BIG) throw new Fault({ error: t(`Zu groß: ${Math.ceil(l.size / (1 << 20))} MB, bis 10 MB gehen.`, `Too big: ${Math.ceil(l.size / (1 << 20))} MB, up to 10 MB work.`), next: t("Ein kürzeres Video oder ein Foto davon genügt meist.", "A shorter film or a photo of it is mostly enough.") });
      const { status, out } = await up(x, l).catch(() => {
        x.again = f;
        throw new Fault({ error: t("Wartet auf das Internet.", "Waits for the internet.") });
      });
      if (status >= 300 || !out.key) {
        if (status >= 500 && status !== 507) x.again = f;
        throw fromServer(out as { error: string }, status);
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
  again = () => Promise.all(this.list.filter((x) => x.again).map((x) => (x.done = this.put(x, x.again!))));
  /** Waits until everything put here is up, or known not to be. */
  settled = async () => {
    if (this.list.some((x) => x.again && !x.spare)) void this.again();
    while (this.busy) await Promise.all(this.list.map((x) => x.done));
  };
  /** What is not up may stay behind. */
  spare = () => this.bad.forEach((x) => (x.spare = true));
  drop = (i: number) => {
    const [x] = this.list.splice(i, 1);
    this.over = 0;
    if (!x) return;
    x.stop?.();
    if (x.look) URL.revokeObjectURL(x.look);
    this.said = t(`${x.name} ist weg.`, `${x.name} is gone.`);
  };
  /** Takes away those that went, and what cannot go anyway; or all of them. */
  clear = (keys?: string[]) => {
    const goes = (x: Put) => !keys || keys.includes(x.key) || (!!x.spare && !x.again);
    for (const x of this.list) if (x.look && goes(x)) URL.revokeObjectURL(x.look);
    this.list = this.list.filter((x) => !goes(x));
    for (const x of this.list) x.spare = false;
    this.over = 0;
  };
  /** Pictures in the clipboard come along; text goes where it always goes. */
  paste = (e: ClipboardEvent) => {
    const f = [...(e.clipboardData?.files ?? [])];
    if (f.length) (e.preventDefault(), this.add(f));
  };
}
