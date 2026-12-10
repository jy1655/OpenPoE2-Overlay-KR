type Messages = Record<string, string>

function assemble(groups: Record<string, Messages>): Messages {
  return Object.assign({}, ...Object.values(groups))
}

export const en = assemble(import.meta.glob<Messages>('./*/en.ts', { eager: true, import: 'default' }))
export const ko = assemble(import.meta.glob<Messages>('./*/ko.ts', { eager: true, import: 'default' }))
export const ru = assemble(import.meta.glob<Messages>('./*/ru.ts', { eager: true, import: 'default' }))
export const tr = assemble(import.meta.glob<Messages>('./*/tr.ts', { eager: true, import: 'default' }))
export const zh = assemble(import.meta.glob<Messages>('./*/zh.ts', { eager: true, import: 'default' }))
