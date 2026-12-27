interface Mounted {
  unmount: () => void;
}

const mounted: Mounted[] = [];

// 出したままの部品が次のテストの出来事を拾わないよう、覚えておいて afterEach で外す
export function track<T extends Mounted>(wrapper: T): T {
  mounted.push(wrapper);
  return wrapper;
}

export function unmountAll(): void {
  for (const wrapper of mounted.splice(0)) {
    wrapper.unmount();
  }
}
