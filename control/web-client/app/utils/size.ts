export function gbToMiB(s: string | number): number | null {
  const v = String(s).trim()
  if (!/^\d+(\.\d+)?$/.test(v)) return null
  return Math.round(Number(v) * 1024)
}

export function miBToGB(mib: number): string {
  if (!mib) return ''
  return String(Number((mib / 1024).toFixed(3)))
}

export function sizeStrToMiB(s: string): number | null {
  const m = /^(\d+)([KkMmGgTt]?)$/.exec(s.trim())
  if (!m) return null
  const mult: Record<string, number> = { '': 1, k: 1 << 10, m: 1 << 20, g: 1 << 30, t: 2 ** 40 }
  return Math.ceil(Number(m[1]) * (mult[m[2]!.toLowerCase()] ?? 1) / (1 << 20))
}

export function miBToSizeStr(mib: number): string {
  return mib % 1024 === 0 ? `${mib / 1024}G` : `${mib}M`
}

export function gbToSizeStr(s: string | number): string {
  const mib = gbToMiB(s)
  return mib ? miBToSizeStr(mib) : ''
}
