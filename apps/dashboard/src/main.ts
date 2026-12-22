import { createApp } from "vue";
import { createPinia } from "pinia";
import App from "./App.vue";
import { router } from "./router";
import { initAppearance } from "./lib/theme";
import "./styles/tokens.css";
import "./styles/main.css";

initAppearance();

createApp(App).use(createPinia()).use(router).mount("#app");
