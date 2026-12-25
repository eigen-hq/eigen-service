<script lang="ts">
  // A file did not make it: whether the words go without it is theirs to say.
  import { t } from "@cell/app/words";
  import Mascot from "@cell/ui/Mascot.svelte";
  import type { Files } from "./files.svelte.ts";
  let { files, busy, go }: { files: Files; busy: boolean; go: () => void } = $props();
  const one = $derived(files.bad.length === 1 ? files.bad[0]!.name : "");
</script>

<div class="lost" role="alert">
  <Mascot mood="think" size={44} />
  <div>
    <p class="b1">{one ? t(`${one} ist noch nicht dabei.`, `${one} is not with it yet.`) : t(`${files.bad.length} Dateien sind noch nicht dabei.`, `${files.bad.length} files are not with it yet.`)}</p>
    <p class="t2">{t("Der Text kann schon los, das andere geht auch später noch.", "The text can go already, the rest works later too.")}</p>
    <div class="acts">
      <button type="button" class="b p l" disabled={busy} onclick={go}>{t("Erst einmal ohne senden", "Send without for now")}</button>
      {#if files.bad.some((x) => x.again)}<button type="button" class="b l" disabled={busy} onclick={files.again}>{t("Noch einmal versuchen", "Try again")}</button>{/if}
    </div>
  </div>
</div>
