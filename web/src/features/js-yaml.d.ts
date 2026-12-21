declare module 'js-yaml' {
  export function dump(value: unknown, options: { noRefs: boolean; lineWidth: number; forceQuotes: boolean; quotingType: string }): string
}
