const MAX_FILES = 50
const MAX_BYTES = 20 * 1024 * 1024
const MAX_FILE = 2 * 1024 * 1024

/** Divide a seleção em envios que respeitam os limites da API. */
export function chunkFiles<T extends { size: number }>(files: T[]): T[][] {
  const groups: T[][] = []
  let bytes = 0
  for (const f of files) {
    const current = groups.at(-1)
    if (!current || current.length === MAX_FILES || bytes + f.size > MAX_BYTES) {
      groups.push([f])
      bytes = f.size
    } else {
      current.push(f)
      bytes += f.size
    }
  }
  return groups
}

export const isTooLarge = (f: { size: number }) => f.size > MAX_FILE
