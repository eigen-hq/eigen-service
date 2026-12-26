<script lang="ts">
  // Where customers write to: a shared mailbox of the cell with one press,
  // or any other mailbox with its password. Where its servers are not found by
  // themselves, it asks who the mail is with, and for the servers last (S-97).
  import { ago, asFault, data, Doing, t, tell, type Me } from "@cell/app";
  import Fault from "@cell/app/Fault.svelte";
  import Menu from "@cell/app/Menu.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { api } from "./api.ts";

  let { me, first = false }: { me: Me; first?: boolean } = $props();
  const list = data(() => api.listBoxes(), ["box", "x_box"]);
  const v = $derived(list.value);
  const offers = $derived([...(v?.free ?? []).map((address) => ({ address, name: "" })), ...(v?.cell ?? [])]);
  let way = $state<"" | "other" | "new">("");
  let address = $state(""), password = $state(""), name = $state(""), login = $state(""), sure = $state(false);
  type With = Awaited<ReturnType<typeof api.listProviders>>["providers"][number];
  // Whom the mail is with: nobody has asked yet, one of these, or another one, whose servers one types.
  let known = $state.raw<With[]>(), provider = $state.raw<With>(), account = $state(""), servers = $state(false), searched = $state(false);
  const ask = () => doing.do(async () => void (known = (await api.listProviders()).providers));
  const choose = (p?: With) => ((provider = p), (servers = !p), (account = ""), (doing.fault = undefined));
  let imap = $state({ host: "", port: 993 }), smtp = $state({ host: "", port: 465 });
  // 143 and 587 begin in the open and switch; the others are encrypted from the first byte.
  const server = (x: { host: string; port: number }) => (servers && x.host ? { ...x, tls: [143, 587, 25].includes(x.port) ? "starttls" : "tls" } : undefined);
  const doing = new Doing();
  const join = (a: string) =>
    doing.do(async () => {
      await api.connectCellBox({ address: a });
      way = "";
      address = "";
      tell(t(`Ich lese jetzt ${a.includes("@") ? a : `${a}@${v?.domain}`}.`, `I read ${a.includes("@") ? a : `${a}@${v?.domain}`} now.`));
      await list.again();
    }, true);
  const connect = () =>
    doing.do(async () => {
      try {
        await api.connectBox({ address, password, name: name || undefined, login: login || undefined, provider: provider?.id, account: account.trim() || undefined, imap: server(imap), smtp: server(smtp), sure: sure || undefined });
      } catch (e) {
        if (asFault(e).code !== "mailbox-unknown" || known) throw e;
        known = (await api.listProviders()).providers;
        searched = true;
        return;
      }
      way = "";
      password = "";
      known = provider = undefined;
      servers = false;
      tell(t(`Ich lese jetzt ${address}.`, `I read ${address} now.`));
      address = "";
      await list.again();
    }, true);
  const wrong = $derived(doing.fault && asFault(doing.fault)), meant = $derived(wrong?.code === "address-meant" ? wrong.raw : "");
  const domain = (a: string) => a.trim().split("@").pop();
  const drop = (id: number) => doing.do(async () => (await api.disconnectBox({ box: id }), tell(t("Ich lese dort nicht mehr mit.", "I no longer read there."), { undo: true }), await list.again()));
</script>

{#if list.fault && !v}<Fault fault={list.fault} again={list.again} />
{:else if !v}<div class="wait" style:height="120px"></div>
{:else}
  {#if v.boxes.length}
    <ul class="rows">
      {#each v.boxes as b (b.id)}
        <li class="row">
          <span class="ic" class:bad={b.fault}><Icon name={b.fault ? "warn" : "mail"} size={18} /></span>
          <div class="mid"><b class="cut">{b.address}</b><small class="t2">{b.fault ? b.fault.error : b.learned?.state === "reading" ? t(`Ich lese eure alten Antworten, ${b.learned.read} von ${b.learned.of}`, `I am reading your old answers, ${b.learned.read} of ${b.learned.of}`) : b.readAt ? t(`Zuletzt gelesen ${ago(b.readAt)}`, `Last read ${ago(b.readAt)}`) : t("Ich sehe gerade zum ersten Mal hinein", "I am having a first look")}</small></div>
          {#if me.person.admin}<Menu label={t(`Mehr zu ${b.address}`, `More on ${b.address}`)} items={[{ label: t("Nicht mehr mitlesen", "Stop reading it"), bad: true, press: () => drop(b.id) }]}><Icon name="dots" size={16} /></Menu>{/if}
        </li>
      {/each}
    </ul>
  {/if}
  {#if !me.person.admin}
    {#if !v.boxes.length}<p class="t2">{t("Ein Postfach verbindet ein Admin.", "An admin connects a mailbox.")}</p>{/if}
  {:else if way === ""}
    {#if offers.length || v.make}<p class="small t2 along">{first ? t("Ich lese dort dann mit und verschiebe nichts. Eine Antwort geht erst raus, wenn ihr Ja sagt.", "I then read along there and move nothing. An answer leaves only once you say yes.") : t("Ich lese dort dann mit und verschiebe nichts. Allein antworte ich nur zu Themen, bei denen ihr Ja gesagt habt.", "I then read along there and move nothing. Alone I answer only on topics you said yes to.")}</p>{/if}
    <div class="ways" class:first>
      {#each offers as o (o.address)}
        <button class="way" disabled={doing.now} onclick={() => join(o.address)}><span class="ic"><Icon name="mail" size={18} /></span><span><b>{o.address}</b><small class="t2">{t("Euer Postfach hier, ein Klick genügt", "Your mailbox here, one click is enough")}</small></span></button>
      {/each}
      {#if v.make}<button class="way" onclick={() => ((way = "new"), (address = "kontakt"))}><span class="ic"><Icon name="plus" size={18} /></span><span><b>{t("Neue Adresse anlegen", "Make a new address")}</b><small class="t2">{t(`Zum Beispiel kontakt@${v.domain}`, `Such as contact@${v.domain}`)}</small></span></button>{/if}
      <button class="way" onclick={() => (way = "other")}><span class="ic"><Icon name="login" size={18} /></span><span><b>{offers.length || v.make ? t("Postfach bei einem anderen Anbieter", "A mailbox with another provider") : v.boxes.length ? t("Noch ein Postfach verbinden", "Connect another mailbox") : t("Euer Postfach verbinden", "Connect your mailbox")}</b><small class="t2">{t("Mit Adresse und Passwort", "With its address and password")}</small></span></button>
    </div>
  {:else if way === "new"}
    <form class="form" onsubmit={(e) => (e.preventDefault(), void join(address.trim()))}>
      <label class="field"><span>{t("Die Adresse, an die Kunden schreiben", "The address customers write to")}</span><span class="at"><!-- svelte-ignore a11y_autofocus --><input autofocus bind:value={address} autocomplete="off" spellcheck="false" /><span class="t2">@{v.domain}</span></span></label>
      <div class="acts"><button class="b p l" disabled={!address.trim() || doing.now}>{t("Anlegen und verbinden", "Make and connect it")}</button><button type="button" class="b l" onclick={() => (way = "")}>{t("Zurück", "Back")}</button></div>
    </form>
  {:else}
    <form class="form" onsubmit={(e) => (e.preventDefault(), void connect())}>
      <p class="t2 stays">{t("Eure Mails bleiben, wo sie sind, auch in Outlook und auf dem Handy: Ich lese mit, ohne etwas zu verschieben oder als gelesen zu markieren, und ohne ein Ja von euch geht nichts raus.", "Your mails stay where they are, also in Outlook and on your phone: I read along without moving anything or marking it as read, and nothing leaves without a yes from you.")}</p>
      <label class="field"><span>{t("Adresse", "Address")}</span><!-- svelte-ignore a11y_autofocus --><input autofocus type="email" bind:value={address} oninput={() => ((doing.fault = undefined), (sure = false))} autocomplete="off" placeholder="info@example.com" /></label>
      <label class="field"><span>{t("Passwort", "Password")}</span><input type="password" bind:value={password} autocomplete="new-password" /></label>
      {#if !known}<p class="small t2">{t("Bei Google und einigen anderen brauchst du ein App-Passwort, das legst du dort unter Sicherheit an.", "Google and some others need an app password, which you make there under Security.")}</p>
      {:else}
        <fieldset class="with">
          <legend>{t("Bei wem habt ihr eure Mail?", "Who is your mail with?")}</legend>
          <p class="small t2">{searched ? t("Von selbst finde ich es nicht. ", "I cannot find it by myself. ") : ""}{t("Es steht auf der Rechnung, oft ist es derselbe Anbieter wie bei der Website.", "It stands on the invoice, and often it is the same provider as for the website.")}</p>
          <div class="chips">{#each known as p (p.id)}<button type="button" class="b" aria-pressed={provider?.id === p.id} onclick={() => choose(p)}>{p.name}</button>{/each}<button type="button" class="b" aria-pressed={servers} onclick={() => choose()}>{t("Bei jemand anderem", "With someone else")}</button></div>
        </fieldset>
        {#if provider?.asks}<label class="field"><span>{provider.asks}</span><input bind:value={account} autocomplete="off" spellcheck="false" /></label>{/if}
        {#if provider?.hint}<p class="small t2">{provider.hint}</p>{/if}
      {/if}
      {#if servers}
        <p class="small t2">{t("Dann brauche ich die Namen der beiden Server. Sie stehen in der Hilfe eures Anbieters, meist unter „E-Mail-Programm einrichten“, oder in den Einstellungen eures Mailprogramms.", "Then I need the names of the two servers. They stand in your provider's help, mostly under \"Set up a mail program\", or in the settings of your mail program.")}</p>
        <label class="field"><span>{t("Anmeldename, wenn es nicht die Adresse ist", "Login name, if it is not the address")}</span><input bind:value={login} autocomplete="off" /></label>
        <div class="two">
          <label class="field"><span>{t("Server zum Lesen (IMAP)", "Server for reading (IMAP)")}</span><input bind:value={imap.host} placeholder="imap.example.com" autocomplete="off" /></label><label class="field port"><span>Port</span><input type="number" bind:value={imap.port} /></label>
          <label class="field"><span>{t("Server zum Senden (SMTP)", "Server for sending (SMTP)")}</span><input bind:value={smtp.host} placeholder="smtp.example.com" autocomplete="off" /></label><label class="field port"><span>Port</span><input type="number" bind:value={smtp.port} /></label>
        </div>
      {/if}
      <div class="acts"><button class="b p l" disabled={!address.trim() || !password || doing.now || (!!provider?.asks && !account.trim()) || (servers && !(imap.host.trim() && smtp.host.trim()))}>{doing.now ? t("Ich probiere es", "Trying it") : t("Verbinden", "Connect")}</button><button type="button" class="b l" onclick={() => (way = "")}>{t("Zurück", "Back")}</button>{#if !known && !wrong}<button type="button" class="b q l" onclick={ask}>{t("Anbieter wählen", "Choose the provider")}</button>{/if}</div>
    </form>
  {/if}
  {#if meant && way === "other"}
    <div class="err"><Fault fault={{ message: wrong!.message, code: wrong!.code, detail: wrong!.detail, next: "", raw: "" }} small><button class="b p" disabled={doing.now} onclick={() => ((address = meant), void connect())}>{t(`Ja, ${domain(meant)}`, `Yes, ${domain(meant)}`)}</button><button class="b" disabled={doing.now} onclick={() => ((sure = true), void connect())}>{t(`Nein, ${domain(address)} stimmt`, `No, ${domain(address)} is right`)}</button></Fault></div>
  {:else if wrong}<div class="err"><Fault fault={wrong} small>{#if way === "other" && !known && wrong.code.startsWith("mailbox-")}<button class="b" onclick={ask}>{t("Anbieter wählen", "Choose the provider")}</button>{/if}</Fault></div>{/if}
{/if}

<style>
  .ic {
    display: grid;
    place-items: center;
    flex: none;
    width: 40px;
    height: 40px;
    border-radius: 12px;
    background: var(--field);
  }
  .bad {
    color: var(--warn);
  }
  b {
    display: block;
    font-weight: 600;
  }
  small {
    display: block;
    font-size: var(--t-sm);
    line-height: 1.35;
  }
  .ways {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 260px), 1fr));
    gap: 10px;
  }
  .along {
    margin-bottom: 12px;
  }
  .rows + .along,
  .rows + .ways {
    margin-top: 16px;
  }
  .way {
    display: flex;
    align-items: center;
    gap: 14px;
    min-width: 0;
    padding: 14px;
    border: 0;
    border-radius: var(--r-md);
    background: var(--field);
    text-align: left;
    overflow-wrap: anywhere;
    transition: background var(--d1) var(--ease);
  }
  .way:hover {
    background: var(--tint2);
  }
  .way .ic {
    background: var(--ink);
    color: var(--bg-page);
  }
  .form {
    display: grid;
    gap: 14px;
    max-width: 560px;
  }
  .rows + .form {
    margin-top: 16px;
  }
  .stays {
    line-height: 1.5;
  }
  .with {
    display: grid;
    gap: 8px;
    min-width: 0;
    padding: 0;
    border: 0;
  }
  legend {
    margin-bottom: 4px;
    padding: 0;
    font-weight: 600;
  }
  .chips {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .chips [aria-pressed="true"] {
    background: var(--ink) !important;
    color: var(--bg-page);
  }
  .at {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  .two {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 90px;
    gap: 14px 10px;
  }
  .err {
    margin-top: 14px;
  }
</style>
