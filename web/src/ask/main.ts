// The page for customers stands alone: no sign-in, nothing of the app inside.
import "./look.ts";
import "@cell/ui/keyboard";
import "@cell/ui/tokens.css";
import "@cell/ui/base.css";
import "@fontsource-variable/plus-jakarta-sans";
import "@cell/app/app.css";
import { mount } from "svelte";
import Ask from "./Ask.svelte";
import { learn } from "./words.ts";

void learn().then(() => mount(Ask, { target: document.getElementById("app")! }));
