import { computed, reactive, ref, watch } from "vue";
import type { ComputedRef, Ref } from "vue";

import { logoFormat } from "../files/logoFormat";
import { loadInputs, saveInputs, saveLogo } from "../files/savedInputs";
import type { Inputs } from "../files/savedInputs";
import type { FontId } from "../model/font";
import { defaultParams } from "../model/plate";
import type { PlateParams } from "../model/plate";
import { initialSize } from "../model/plateSize";
import { coreText } from "../model/text";
import { useCore } from "./useCore";
import type { Core } from "./useCore";
import { useFont } from "./useFont";
import type { FontLoader } from "./useFont";
import { useLogo } from "./useLogo";
import type { Logo } from "./useLogo";

export interface Plate {
  // 変えるときは change を通す
  params: Readonly<PlateParams>;
  change: (values: Partial<PlateParams>) => void;
  // 多色（AMS）のプリンターで刷る
  ams: Readonly<Ref<boolean>>;
  setAms: (ams: boolean) => void;
  fontId: Ref<FontId>;
  colors: Ref<Inputs["colors"]>;
  // 空白でも目に見えない文字でもない文字がある
  hasText: ComputedRef<boolean>;
  logo: Logo;
  // PNG か JPG のロゴがあり、ロゴにする部分（params.logoArea）を選べる
  areaSelectable: ComputedRef<boolean>;
  font: FontLoader;
  core: Core;
}

// 画面の入力をまとめて持ち、変わるたびに生成する。再読み込みで消えないよう、タブを閉じるまで残す
export function usePlate(): Plate {
  const saved = loadInputs();
  const params = reactive(saved.params);
  const ams = ref(saved.ams);
  // 自分で選んだサイズは、プリンターを切り替えても変えない
  const sizeChosen = ref(saved.sizeChosen);
  const fontId = ref(saved.fontId);
  const colors = ref(saved.colors);
  const hasText = computed(() => coreText(params.text) !== "");
  const core = useCore();
  const logo = useLogo(saved.logo);
  // 数 MB あるので、文字を入れるまで取りに行かない
  const font = useFont(() => (hasText.value ? fontId.value : undefined));

  const areaSelectable = computed(() => {
    const bytes = logo.logo.value?.bytes;
    return bytes !== undefined && logoFormat(bytes) !== "svg";
  });
  // 前の絵に合わせた選び方を、次の絵に引き継がない。生成が 1 回で済むよう、下の watch より先に置く
  watch(logo.logo, () => {
    params.logoArea = defaultParams.logoArea;
  });

  // 文字がないあいだは、文字の大きさを変えても生成しない
  const used = computed(() =>
    JSON.stringify(hasText.value ? params : { ...params, text: "", textMm: 0 }),
  );
  watch(
    [used, logo.logo, font.font],
    () => core.generate(params, logo.logo.value?.bytes, font.font.value),
    { immediate: true },
  );

  const inputs = computed<Inputs>(() => ({
    params: { ...params },
    ams: ams.value,
    sizeChosen: sizeChosen.value,
    fontId: fontId.value,
    colors: colors.value,
  }));
  watch([inputs, logo.logo], ([values, file], [, before]) => {
    // 名前だけが新しくなって前の画像と組にならないよう、画像を先に書く
    if (file !== before) {
      saveLogo(file?.bytes);
    }
    saveInputs(values, file?.name);
  });

  // 残せなかった画像の名前を消し、再読み込みで同じお知らせをまた出さない。
  // 選択に失敗しただけでは消さないよう、エラーの変化ではなく閉じたときに書く
  function dismiss() {
    logo.dismiss();
    saveInputs(inputs.value, logo.logo.value?.name);
  }

  function change(values: Partial<PlateParams>) {
    if (values.widthMm !== undefined || values.heightMm !== undefined) {
      sizeChosen.value = true;
    }
    Object.assign(params, values);
  }

  function setAms(value: boolean) {
    ams.value = value;
    if (!sizeChosen.value) {
      const { mm } = initialSize(value);
      Object.assign(params, { widthMm: mm, heightMm: mm });
    }
  }

  return {
    params,
    change,
    ams,
    setAms,
    fontId,
    colors,
    hasText,
    logo: { ...logo, dismiss },
    areaSelectable,
    font,
    core,
  };
}
