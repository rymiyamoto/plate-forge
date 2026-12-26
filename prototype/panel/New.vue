<script setup lang="ts">
import PlatePreview from "../components/PlatePreview.vue";
import Btn from "./Btn.vue"; import EpFine from "./EpFine.vue"; import EpLogo from "./EpLogo.vue"; import EpSize from "./EpSize.vue"; import EpStand from "./EpStand.vue"; import EpText from "./EpText.vue";
import Info from "./Info.vue"; import Notice from "./Notice.vue"; import Q from "./Q.vue"; import SecColor from "./SecColor.vue"; import SecFine from "./SecFine.vue"; import SecLogo from "./SecLogo.vue"; import SecPrinter from "./SecPrinter.vue"; import SecSize from "./SecSize.vue"; import SecStand from "./SecStand.vue"; import SecText from "./SecText.vue";
import { computed } from "vue";
import { change, copy, files, parts, plate, ready, save, ui } from "./store";
const { stale } = plate.core;
const S = computed(() => (ui.look === "ep" ? { Logo: EpLogo, Text: EpText, Size: EpSize, Stand: EpStand, Fine: EpFine } : { Logo: SecLogo, Text: SecText, Size: SecSize, Stand: SecStand, Fine: SecFine }));
</script>
<template>
  <div class="app n" :class="ui.look">
    <div class="top"><h1>plate-forge</h1><button type="button" class="help" @click="ui.info = ui.info ? '' : 'about'">ヘルプ</button></div>
    <aside class="side" aria-label="プレートの設定"><div class="scroll">
      <component :is="S.Logo" /><component :is="S.Text" /><SecColor />
      <div class="group"><component :is="S.Size" /><component :is="S.Stand" /><component :is="S.Fine" only="thick" /></div>
      <SecPrinter /></div></aside>
    <main><PlatePreview :parts="parts" :stale="stale" />
      <Notice />
      <p v-if="ui.note" class="note" role="status">{{ ui.note }}<button @click="ui.note = ''">閉じる</button></p>
      <span class="dims">{{ plate.params.widthMm }} × {{ plate.params.heightMm }} mm</span><Info /></main>
    <section class="dock" aria-label="できたもの">
      <div class="files"><h2>生成ファイル<Q v-if="plate.params.tab" t="stand" label="台座" /></h2>
        <div v-for="(f, i) in files" :key="f.f" class="out"><span><b>{{ f.name }}</b><small>{{ f.what }}</small></span><Btn :main="i === 0" :aria-disabled="!ready" @click="save(f.f)">保存</Btn></div></div>
      <div class="gcode"><h2>色替えの G-code<Q t="gcode" label="色替え" /></h2>
        <p v-if="ui.printer === 'ams'" class="hint">多色で刷るときは要りません</p>
        <p v-else-if="!change" class="hint">画像か文字を入れると、ここに出ます</p>
        <template v-else><div class="out"><code>{{ change.gcode }}</code><Btn @click="copy">コピー</Btn></div><p class="hint">高さ {{ change.heightMm }} mm の層の前で止まり、フィラメントを替えられます</p></template></div>
    </section>
  </div>
</template>
