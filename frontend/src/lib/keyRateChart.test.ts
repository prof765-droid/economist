import { expect, test } from 'vitest'
import { dayNumber, lastYear, toSteps, xTicks, yScale } from './keyRateChart'

test('последний год — от последней точки, дата годом раньше не входит', () => {
  const rates = [
    { date: '2025-11-19', value: '21.0000' },
    { date: '2025-11-20', value: '16.5000' },
    { date: '2025-11-21', value: '16.5000' },
    { date: '2026-11-20', value: '16.0000' },
  ]

  expect(lastYear(rates).map((r) => r.date)).toEqual(['2025-11-21', '2026-11-20'])
})

test('последний год от 29 февраля — граница 28 февраля прошлого года не входит', () => {
  const rates = [
    { date: '2027-02-28', value: '16.0000' },
    { date: '2027-03-01', value: '16.0000' },
    { date: '2028-02-29', value: '15.0000' },
  ]

  expect(lastYear(rates).map((r) => r.date)).toEqual(['2027-03-01', '2028-02-29'])
})

test('последний год пустого списка — пусто', () => {
  expect(lastYear([])).toEqual([])
})

test('дни с одной ставкой склеиваются в ступеньку', () => {
  const rates = [
    { date: '2026-10-23', value: '16.5000' },
    { date: '2026-10-24', value: '16.5000' },
    { date: '2026-10-27', value: '16.0000' },
    { date: '2026-10-28', value: '16.0000' },
  ]

  expect(toSteps(rates)).toEqual([
    { from: '2026-10-23', value: '16.5000' },
    { from: '2026-10-27', value: '16.0000' },
  ])
})

test('возврат к прежней ставке — новая ступенька', () => {
  const rates = [
    { date: '2026-01-01', value: '15.0000' },
    { date: '2026-02-01', value: '16.0000' },
    { date: '2026-03-01', value: '15.0000' },
  ]

  expect(toSteps(rates)).toHaveLength(3)
})

test('пустой список — нет ступенек', () => {
  expect(toSteps([])).toEqual([])
})

test('номер дня не зависит от часового пояса и учитывает високосный год', () => {
  expect(dayNumber('1970-01-02')).toBe(1)
  expect(dayNumber('2028-03-01') - dayNumber('2028-02-28')).toBe(2)
})

test('ось Y — круглые границы вокруг ставок, не больше пяти делений', () => {
  expect(yScale([16.5, 21, 14])).toEqual({ min: 14, max: 22, ticks: [14, 16, 18, 20, 22] })
})

test('узкий диапазон — мелкий шаг', () => {
  expect(yScale([16.5, 17])).toEqual({ min: 16.5, max: 17, ticks: [16.5, 16.75, 17] })
})

test('одна ставка за весь период — ось раздвигается, линия не на краю', () => {
  expect(yScale([14])).toEqual({ min: 13, max: 15, ticks: [13, 13.5, 14, 14.5, 15] })
})

test('до двух лет — подписи по кварталам, строго внутри периода', () => {
  expect(xTicks('2025-12-04', '2026-12-04')).toEqual([
    { date: '2026-01-01', label: 'янв 2026' },
    { date: '2026-04-01', label: 'апр 2026' },
    { date: '2026-07-01', label: 'июл 2026' },
    { date: '2026-10-01', label: 'окт 2026' },
  ])
})

test('дольше двух лет — подписи по годам', () => {
  expect(xTicks('2013-09-17', '2016-06-01').map((t) => t.label)).toEqual(['2014', '2015', '2016'])
})
