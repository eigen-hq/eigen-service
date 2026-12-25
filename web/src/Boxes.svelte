<script lang="ts">
  // Where customers write to: a shared mailbox of the cell with one press,
  // or any other mailbox with its password.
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
  let address = $state(""), password = $state(""), name = $state(""), servers = $state(false), login = $state("");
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
  const connect = (sure = false) =>
    doing.do(async () => {
      await api.connectBox({ address, password, name: name || undefined, login: login || undefined, imap: server(imap), smtp: server(smtp), sure: sure || undefined });
      way = "";
      password = "";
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
      <label class="field"><span>{t("Adresse", "Address")}</span><!-- svelte-ignore a11y_autofocus --><input autofocus type="email" bind:value={address} oninput={() => (doing.fault = undefined)} autocomplete="off" placeholder="info@example.com" /></label>
      <label class="field"><span>{t("Passwort", "Password")}</span><input type="password" bind:value={password} autocomplete="new-password" /></label>
      <p class="small t2">{t("Bei Google und einigen anderen brauchst du ein App-Passwort, das legst du dort unter Sicherheit an.", "Google and some others need an app password, which you make there under Security.")}</p>
      {#if servers}
        <label class="field"><span>{t("Anmeldename, wenn es nicht die Adresse ist", "Login name, if it is not the address")}</span><input bind:value={login} autocomplete="off" /></label>
        <div class="two">
          <label class="field"><span>{t("Server zum Lesen (IMAP)", "Server for reading (IMAP)")}</span><input bind:value={imap.host} placeholder="imap.example.com" autocomplete="off" /></label><label class="field port"><span>Port</span><input type="number" bind:value={imap.port} /></label>
          <label class="field"><span>{t("Server zum Senden (SMTP)", "Server for sending (SMTP)")}</span><input bind:value={smtp.host} placeholder="smtp.example.com" autocomplete="off" /></label><label class="field port"><span>Port</span><input type="number" bind:value={smtp.port} /></label>
        </div>
      {/if}
      <div class="acts"><button class="b p l" disabled={!address.trim() || !password || doing.now}>{doing.now ? t("Ich probiere es", "Trying it") : t("Verbinden", "Connect")}</button><button type="button" class="b l" onclick={() => (way = "")}>{t("Zurück", "Back")}</button>{#if !servers && !wrong}<button type="button" class="b q l" onclick={() => (servers = true)}>{t("Server selbst angeben", "Enter the servers")}</button>{/if}</div>
    </form>
  {/if}
  {#if meant && way === "other"}
    <div class="err"><Fault fault={{ message: wrong!.message, code: wrong!.code, detail: wrong!.detail, next: "", raw: "" }} small><button class="b p" disabled={doing.now} onclick={() => ((address = meant), void connect())}>{t(`Ja, ${domain(meant)}`, `Yes, ${domain(meant)}`)}</button><button class="b" disabled={doing.now} onclick={() => connect(true)}>{t(`Nein, ${domain(address)} stimmt`, `No, ${domain(address)} is right`)}</button></Fault></div>
  {:else if wrong}<div class="err"><Fault fault={wrong} small>{#if way === "other" && !servers && wrong.code.startsWith("mailbox-")}<button class="b" onclick={() => ((servers = true), (doing.fault = undefined))}>{t("Server selbst angeben", "Enter the servers")}</button>{/if}</Fault></div>{/if}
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
