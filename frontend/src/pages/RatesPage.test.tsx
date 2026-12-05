import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { createMemoryRouter } from 'react-router'
import { RouterProvider } from 'react-router/dom'
import { afterEach, expect, test, vi } from 'vitest'
import type { KeyRatesResponse } from '../api/types'
import { routes } from '../routes'

const response: KeyRatesResponse = {
  rates: [
    // старше года до последней точки — на график не попадает
    { date: '2025-11-20', value: '21.0000' },
    { date: '2026-10-23', value: '16.5000' },
    { date: '2026-10-24', value: '16.5000' },
    { date: '2026-10-27', value: '16.0000' },
    { date: '2026-11-20', value: '16.0000' },
  ],
}

afterEach(() => {
  vi.restoreAllMocks()
})

function renderRates() {
  render(<RouterProvider router={createMemoryRouter(routes, { initialEntries: ['/rates'] })} />)
}

test('показывает последнюю ставку с датой и график за последний год', async () => {
  const fetch = vi.spyOn(globalThis, 'fetch').mockResolvedValue(Response.json(response))

  renderRates()

  // «16 %» есть и в подписях оси, поэтому проверяем строку текущей ставки целиком
  expect((await screen.findByText('на 20.11.2026')).parentElement).toHaveTextContent('16 % на 20.11.2026')
  expect(screen.getByRole('img', { name: 'График ключевой ставки с 23.10.2026 по 20.11.2026: от 16 до 16,5 %' }))
    .toBeInTheDocument()
  expect(fetch).toHaveBeenCalledWith('/api/rate/list', undefined)
})

test('вкладка «Ставка ЦБ» активна на /rates', async () => {
  vi.spyOn(globalThis, 'fetch').mockResolvedValue(Response.json(response))

  renderRates()

  expect(await screen.findByRole('link', { name: 'Ставка ЦБ' })).toHaveAttribute('aria-current', 'page')
  expect(screen.getByRole('link', { name: 'Ипотечный калькулятор' })).not.toHaveAttribute('aria-current')
})

test('пустая база — сообщение вместо графика', async () => {
  vi.spyOn(globalThis, 'fetch').mockResolvedValue(Response.json({ rates: [] }))

  renderRates()

  expect(await screen.findByText(/Данных пока нет/)).toBeInTheDocument()
  expect(screen.queryByRole('img')).not.toBeInTheDocument()
})

test('rate недоступен — баннер, «Повторить» загружает заново', async () => {
  const fetch = vi.spyOn(globalThis, 'fetch')
    .mockResolvedValueOnce(Response.json({ type: 'about:blank', title: 'Bad Gateway', status: 502 }, { status: 502 }))
    .mockResolvedValueOnce(Response.json(response))

  renderRates()

  expect(await screen.findByRole('alert')).toHaveTextContent('Не удалось загрузить ключевую ставку. Попробуйте ещё раз.')
  await userEvent.click(screen.getByRole('button', { name: 'Повторить' }))

  expect(await screen.findByText('на 20.11.2026')).toBeInTheDocument()
  expect(fetch).toHaveBeenCalledTimes(2)
})

test('429 — баннер без «Повторить»', async () => {
  vi.spyOn(globalThis, 'fetch').mockResolvedValue(
    Response.json({ type: 'about:blank', title: 'Too Many Requests', status: 429 }, { status: 429, headers: { 'Retry-After': '1' } }),
  )

  renderRates()

  expect(await screen.findByRole('alert')).toHaveTextContent('Слишком много запросов. Попробуйте через 1 секунду')
  expect(screen.queryByRole('button', { name: 'Повторить' })).not.toBeInTheDocument()
})
