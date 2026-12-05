import type { KeyRate } from '../api/types'

/** Ступенька: ставка `value` действует с `from` до начала следующей. */
export interface Step {
  from: string
  value: string
}

/**
 * Точки за последний год: от той же даты годом раньше (не включая её) до последней точки.
 * Отсчёт от последней точки, а не от сегодня: после простоя сервиса график не опустеет.
 * Даты сравниваем строками `YYYY-MM-DD`: порядок строк совпадает с порядком дат, а несуществующая
 * граница `2027-02-29` для `2028-02-29` всё равно сравнивается правильно.
 */
export function lastYear(rates: KeyRate[]): KeyRate[] {
  const last = rates.at(-1)
  if (!last) {
    return []
  }
  const [year, rest] = [last.date.slice(0, 4), last.date.slice(4)]
  const cutoff = `${Number(year) - 1}${rest}`

  return rates.filter((rate) => rate.date > cutoff)
}

/**
 * Склеивает дни с одной ставкой в ступеньки: из ~250 рабочих дней за год остаётся около десятка.
 * Строки сравниваем как есть: rate приводит значение к 4 знакам (`14.0000`), равные ставки — равные строки.
 */
export function toSteps(rates: KeyRate[]): Step[] {
  const steps: Step[] = []
  for (const { date, value } of rates) {
    if (steps.at(-1)?.value !== value) {
      steps.push({ from: date, value })
    }
  }

  return steps
}

/**
 * `"2026-11-20"` → номер дня от 1970-01-01, для оси X.
 * `Date.UTC` не зависит от часового пояса, в отличие от `new Date("2026-11-20")` с местным временем.
 */
export function dayNumber(date: string): number {
  const [year, month, day] = date.split('-').map(Number)

  return Date.UTC(year, month - 1, day) / 86_400_000
}

// Шаги сетки по Y: берём первый, при котором линий не больше пяти
const Y_STEPS = [0.25, 0.5, 1, 2, 5, 10]
const MAX_Y_TICKS = 5

export interface YScale {
  min: number
  max: number
  ticks: number[]
}

/**
 * Границы оси Y по круглым значениям вокруг ставок.
 * Числа здесь — только координаты: подписи осей круглые, а значения ставки показываем из строки.
 */
export function yScale(values: number[]): YScale {
  let low = Math.min(...values)
  let high = Math.max(...values)
  // ставка за весь период одна: линия легла бы на край графика, раздвигаем на шаг
  if (low === high) {
    low -= 1
    high += 1
  }

  const step = Y_STEPS.find((s) => Math.ceil(high / s) - Math.floor(low / s) <= MAX_Y_TICKS) ?? Y_STEPS.at(-1)!
  const min = Math.floor(low / step) * step
  const max = Math.ceil(high / step) * step
  const ticks: number[] = []
  // целые индексы, а не min += step: 0.25 + 0.25 + ... накапливает ошибку float
  for (let i = 0; min + i * step <= max; i++) {
    ticks.push(min + i * step)
  }

  return { min, max, ticks }
}

export interface XTick {
  date: string
  label: string
}

const MONTHS = ['янв', 'фев', 'мар', 'апр', 'май', 'июн', 'июл', 'авг', 'сен', 'окт', 'ноя', 'дек']

/**
 * Подписи оси X строго внутри периода: до двух лет — начала кварталов («янв 2026»), дольше — начала лет.
 * Месяцы перебираем строками, без `Date`.
 */
export function xTicks(from: string, to: string): XTick[] {
  const yearly = dayNumber(to) - dayNumber(from) > 2 * 365
  let [year, month] = from.split('-').map(Number)
  const ticks: XTick[] = []

  for (;;) {
    month += 1
    if (month > 12) {
      month = 1
      year += 1
    }
    const date = `${year}-${String(month).padStart(2, '0')}-01`
    if (date >= to) {
      break
    }
    if (yearly ? month === 1 : month % 3 === 1) {
      ticks.push({ date, label: yearly ? String(year) : `${MONTHS[month - 1]} ${year}` })
    }
  }

  return ticks
}
