const cyrillicToLatin: Record<string, string> = {
  А: 'A', В: 'B', Е: 'E', К: 'K', М: 'M', Н: 'H', О: 'O', Р: 'P', С: 'C', Т: 'T', У: 'Y', Х: 'X',
}
const latinToCyrillic = Object.fromEntries(Object.entries(cyrillicToLatin).map(([cyrillic, latin]) => [latin, cyrillic]))
const letters = '[ABEKMHOPCTYX]'
const twoDigitRegion = '(?!00)\\d{2}'
const region = `(?:${twoDigitRegion}|[1-9]\\d{2})`
const standardPlate = new RegExp(`^${letters}\\d{3}${letters}{2}${region}$`)
const commercialPlate = new RegExp(`^${letters}{2}\\d{3}${twoDigitRegion}$`)
const seriesOnly = new RegExp(`^(?:${letters}\\d{3}${letters}{2}|${letters}{2}\\d{3})$`)
const topRow = new RegExp(`^${letters}\\d{3}$`)
const bottomRow = new RegExp(`^${letters}{2}${region}$`)
const unclearRegionPlate = new RegExp(`^(${letters}\\d{3}${letters}{2}|${letters}{2}\\d{3})([\\dBOБЗЭ]{2,3})$`)

function normalizeLine(line: string): string {
  return [...line.toUpperCase()].map(character => cyrillicToLatin[character] ?? character)
    .join('')
    .replace(/\s/g, '')
    .replace(/RUS$/, '')
}

function toCyrillic(plate: string): string {
  return [...plate].map(character => latinToCyrillic[character] ?? character).join('')
}

export function plateSeriesWithUnclearRegion(text: string): string | undefined {
  const match = normalizeLine(text.trim()).match(unclearRegionPlate)
  return match && /\D/.test(match[2]) ? toCyrillic(match[1]) : undefined
}

export function isPlateSeries(text: string): boolean {
  return seriesOnly.test(normalizeLine(text))
}

// ГОСТ Р 50577-2018, пункт 3.3. Формат знака не подтверждает его выдачу.
export function findRussianPlate(text: string, allowTwoRows = false): string | undefined {
  const lines = text.split(/\r?\n/).map(normalizeLine).filter(Boolean)
  const candidates = new Set(lines.filter(line => standardPlate.test(line) || commercialPlate.test(line)))
  if (allowTwoRows && lines.length === 2 && topRow.test(lines[0]) && bottomRow.test(lines[1])) {
    candidates.add(lines.join(''))
  }
  if (candidates.size === 1) {
    const [plate] = candidates
    return toCyrillic(plate)
  }
}
