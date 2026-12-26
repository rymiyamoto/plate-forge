// 部品ごとの style が Element Plus の見た目を上書きできるよう、先に読む
import "./style.css";
import { createApp } from "vue";

import App from "./App.vue";

createApp(App).mount("#app");
