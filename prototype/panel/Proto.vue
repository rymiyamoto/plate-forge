<script setup lang="ts">
import { ElDialog, ElTabPane, ElTabs } from "element-plus";
import { computed } from "vue";
import PlatePreview from "../components/PlatePreview.vue";
import EpFine from "./EpFine.vue"; import EpGuide from "./EpGuide.vue"; import EpLogo from "./EpLogo.vue"; import EpSave from "./EpSave.vue"; import EpSize from "./EpSize.vue"; import EpStand from "./EpStand.vue"; import EpText from "./EpText.vue";
import SecFine from "./SecFine.vue"; import SecGuide from "./SecGuide.vue"; import SecLogo from "./SecLogo.vue"; import SecSave from "./SecSave.vue"; import SecSize from "./SecSize.vue"; import SecStand from "./SecStand.vue"; import SecText from "./SecText.vue";
import New from "./New.vue";
import { notices, plate, ui } from "./store";
const { result, stale } = plate.core;
const tabs = { design: "ロゴと文字", shape: "形", print: "保存" };
const views = { n: "新しい案", a: "1枚", b: "タブ", c: "左右" };
const looks = { own: "フレームワークなし", ep: "Element Plus" };
const own = { Logo: SecLogo, Text: SecText, Size: SecSize, Stand: SecStand, Fine: SecFine, Save: SecSave, Guide: SecGuide };
const ep = { Logo: EpLogo, Text: EpText, Size: EpSize, Stand: EpStand, Fine: EpFine, Save: EpSave, Guide: EpGuide };
const S = computed(() => (ui.look === "ep" ? ep : own));
</script>
<template>
  <div class="page">
    <div class="bar"><b>試作の切り替え</b>
      <fieldset><legend>並べ方</legend><label v-for="(l, k) in views" :key="k"><input v-model="ui.v" type="radio" name="v" :value="k" />{{ l }}</label></fieldset>
      <fieldset><legend>見た目</legend><label v-for="(l, k) in looks" :key="k"><input v-model="ui.look" type="radio" name="look" :value="k" />{{ l }}</label></fieldset></div>
    <New v-if="ui.v === 'n'" />
    <div v-else class="app" :class="[ui.v, ui.look]">
      <aside class="side"><header><h1>plate-forge</h1></header>
        <template v-if="ui.v === 'b'">
          <ElTabs v-if="ui.look === 'ep'" v-model="ui.tab" stretch><ElTabPane v-for="(l, k) in tabs" :key="k" :name="k" :label="l" /></ElTabs>
          <nav v-else class="tabs"><button v-for="(l, k) in tabs" :key="k" :aria-pressed="ui.tab === k" @click="ui.tab = k">{{ l }}</button></nav>
          <div class="scroll"><template v-if="ui.tab === 'design'"><component :is="S.Logo" /><component :is="S.Text" /></template><template v-else-if="ui.tab === 'shape'"><component :is="S.Size" /><component :is="S.Stand" /><component :is="S.Fine" open /></template><template v-else><component :is="S.Save" inline /><component :is="S.Guide" v-if="ui.printer === 'single'" /></template></div>
        </template>
        <template v-else>
          <div class="scroll"><component :is="S.Logo" /><component :is="S.Text" /><component :is="S.Size" /><component :is="S.Stand" /><component :is="S.Fine" /></div>
          <footer v-if="ui.v === 'a'"><component :is="S.Save" /></footer>
        </template>
      </aside>
      <main><PlatePreview :parts="result?.parts ?? []" :stale="stale" />
        <ul v-if="notices.length" class="notices" role="status"><li v-for="n in notices" :key="n">{{ n }}</li></ul>
        <p v-if="ui.note" class="note" role="status">{{ ui.note }}<button @click="ui.note = ''">閉じる</button></p>
        <span class="dims">{{ plate.params.widthMm }} × {{ plate.params.heightMm }} mm</span></main>
      <aside v-if="ui.v === 'c'" class="side right"><div class="scroll"><component :is="S.Save" inline /><component :is="S.Guide" v-if="ui.printer === 'single'" /></div></aside>
      <ElDialog v-if="ui.look === 'ep'" v-model="ui.guide" width="min(440px,92vw)" append-to-body><EpGuide /></ElDialog>
      <div v-else-if="ui.guide" class="mask" @click.self="ui.guide = false" @keydown.esc="ui.guide = false"><div class="dialog"><SecGuide /><button class="second" @click="ui.guide = false">閉じる</button></div></div>
    </div>
  </div>
</template>
