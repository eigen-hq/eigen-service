<script lang="ts">
  // A file did not make it: whether the words go without it is theirs to say.
  import { onMount } from "svelte";
  import { t } from "@cell/app/words";
  import Mascot from "@cell/ui/Mascot.svelte";
  import type { Files } from "./files.svelte.ts";
  let { files, go }: { files: Files; /** They said it may stay behind. */ go: () => void } = $props();
  const one = $derived(files.bad.length === 1 ? files.bad[0]!.name : "");
  let here: HTMLElement;
  onMount(() => here.focus({ preventScroll: true })); // the button that brought it is gone or off: from here Tab goes on to the ways out
</script>

<div class="lost" role="alert" tabindex="-1" bind:this={here}>
  <Mascot mood={files.cut ? "sleep" : "think"} size={44} />
  <div>
    <p class="b1">{one ? t(`${one} ist noch nicht dabei.`, `${one} is not with it yet.`) : t(`${files.bad.length} Dateien sind noch nicht dabei.`, `${files.bad.length} files are not with it yet.`)}</p>
    <p class="t2">{files.cut ? t("Das Internet ist gerade weg. Sobald es wieder da ist, geht alles zusammen von selbst raus. Die Seite muss nur so lange offen bleiben.", "The internet is gone right now. As soon as it is back, everything leaves together by itself. This page only has to stay open until then.") : t("Der Text kann schon los, das andere geht auch später noch.", "The text can go already, the rest works later too.")}</p>
    <div class="acts"><button type="button" class={["b l", !files.cut && "p"]} onclick={() => (files.spare(), go())}>{t("Erst einmal ohne senden", "Send without for now")}</button></div>
  </div>
</div>
