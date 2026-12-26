<script setup lang="ts">
import { ElButton } from "element-plus";
import { change, copy } from "./store";
</script>
<template>
  <section class="sec guide">
    <h2>色替えのしかた</h2>
    <ol><li>Bambu Studio の「Layer change G-code」の末尾に、次の行を足します
        <span class="code"><code>{{ change?.gcode }}</code><ElButton @click="copy">コピー</ElButton></span></li>
      <li>高さ {{ change?.heightMm }} mm の層の前で止まるので、フィラメントを替えます</li>
      <li>刷り終わったら、足した行だけを消します（残すと次の造形でも止まります）</li></ol>
    <p class="hint">積層ピッチと初層の高さは、Bambu Studio の設定と同じにしてください</p>
  </section>
</template>
