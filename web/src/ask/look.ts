// The page for customers follows the device's tone and keeps nothing: no
// cookie, no storage, so there is nothing to ask consent for.
import { derive } from "@cell/ui/derive";
import { clean } from "@cell/ui/knobs";

const dark = matchMedia("(prefers-color-scheme: dark)");
function paint() {
  const look = derive(clean(null), dark.matches), root = document.documentElement;
  for (const [k, v] of Object.entries(look.vars)) root.style.setProperty(k, String(v));
  for (const [k, v] of Object.entries(look.flags)) root.dataset[k] = String(v);
  root.toggleAttribute("data-lv", look.flags.live !== "0");
  root.style.colorScheme = dark.matches ? "dark" : "light";
}
dark.addEventListener("change", paint);
paint();
