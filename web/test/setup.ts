/** The few things of a browser that modules look at while they load. Each test may put its own in their place. */
const page = globalThis as Record<string, any>
page.matchMedia ??= () => ({ matches: false, addEventListener() {} })
page.localStorage ??= { getItem: () => null, setItem() {} }
page.addEventListener ??= () => {}
page.document ??= { documentElement: { style: { setProperty() {} }, dataset: {}, classList: { add() {}, toggle() {} } }, querySelector: () => null }
export {}
