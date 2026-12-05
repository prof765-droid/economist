import { useEffect, useState } from 'react'
import { type ApiErrorDetails, getKeyRates, toErrorDetails } from '../api/client'
import type { KeyRate } from '../api/types'
import { ErrorBanner } from '../components/ErrorBanner'
import { KeyRateChart } from '../components/KeyRateChart'
import { errorMessage } from '../lib/errorMessage'
import { formatDate, formatRate } from '../lib/format'
import { lastYear } from '../lib/keyRateChart'
import page from './Page.module.css'
import styles from './RatesPage.module.css'

type State =
  | { status: 'loading' }
  | { status: 'loaded'; rates: KeyRate[] }
  | { status: 'failed'; error: ApiErrorDetails }

export function RatesPage() {
  const [state, setState] = useState<State>({ status: 'loading' })
  // «Повторить» увеличивает счётчик — эффект загружает ставки заново; автоповторов нет (план, фича 27)
  const [attempt, setAttempt] = useState(0)

  useEffect(() => {
    // ответ на устаревший запрос (StrictMode, повтор) не должен перезаписать актуальный
    let ignore = false
    getKeyRates().then(
      ({ rates }) => !ignore && setState({ status: 'loaded', rates }),
      (e: unknown) => !ignore && setState({ status: 'failed', error: toErrorDetails(e) }),
    )

    return () => {
      ignore = true
    }
  }, [attempt])

  function retry() {
    setState({ status: 'loading' })
    setAttempt((n) => n + 1)
  }

  return (
    <main className={page.page}>
      <div className={`${page.section} ${page.card}`}>
        <h1>Ключевая ставка Банка России</h1>
        <Content state={state} onRetry={retry} />
      </div>
    </main>
  )
}

function Content({ state, onRetry }: { state: State; onRetry: () => void }) {
  switch (state.status) {
    case 'loading':
      return <p className={page.hint}>Загружаем ставку…</p>
    case 'failed':
      return (
        <ErrorBanner
          message={errorMessage(state.error, 'Не удалось загрузить ключевую ставку. Попробуйте ещё раз.')}
          onRetry={state.error.kind === 'rateLimited' ? undefined : onRetry}
        />
      )
  }

  // пустая база: rate запущен, но ещё ни разу не сходил в ЦБ
  if (state.rates.length === 0) {
    return <p className={page.hint}>Данных пока нет: сервис ещё не загрузил ставку с сайта Банка России.</p>
  }

  // дата актуальности — дата последней точки, отдельного поля в API нет (дизайн 9.2)
  const latest = state.rates[state.rates.length - 1]

  return (
    <>
      <p className={styles.current}>
        <span className={styles.value}>{formatRate(latest.value)} %</span>
        {/* отступ рисует gap, но без пробела скринридер и копирование получат «16 %на 20.11.2026» */}{' '}
        <span className={page.hint}>на {formatDate(latest.date)}</span>
      </p>
      {/* только последний год (решение фичи 27): API отдаёт всё, срез — на фронте */}
      <KeyRateChart rates={lastYear(state.rates)} />
      <p className={page.hint}>Данные Банка России за последний год по рабочим дням, обновляются автоматически.</p>
    </>
  )
}
