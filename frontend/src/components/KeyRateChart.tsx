import type { KeyRate } from '../api/types'
import { formatDate, formatRate } from '../lib/format'
import { dayNumber, toSteps, xTicks, yScale } from '../lib/keyRateChart'
import styles from './KeyRateChart.module.css'

/**
 * Ступенчатый график ключевой ставки, свой SVG без библиотеки (решение фичи 27).
 * SVG растягивается на всю область (`preserveAspectRatio="none"`, координаты 0–100), а подписи осей —
 * HTML поверх, по процентам: так график тянется по ширине без замера контейнера, а текст не сплющивается.
 * `rates` — непустой список по возрастанию даты, как его отдаёт `/api/rate/list`.
 */
export function KeyRateChart({ rates }: { rates: KeyRate[] }) {
  const steps = toSteps(rates)
  const first = rates[0].date
  const last = rates[rates.length - 1].date
  const start = dayNumber(first)
  // один день данных: ширина периода 0, делить на неё нельзя
  const span = Math.max(dayNumber(last) - start, 1)
  const y = yScale(steps.map((s) => Number(s.value)))

  const toX = (date: string) => ((dayNumber(date) - start) / span) * 100
  const toY = (value: number) => ((y.max - value) / (y.max - y.min)) * 100

  // M — начало, H — ступенька до следующей смены, V — скачок ставки; последняя тянется до конца данных
  const path = steps
    .map((step, i) => {
      const yValue = toY(Number(step.value))
      return i === 0 ? `M0 ${yValue}` : `H${toX(step.from)} V${yValue}`
    })
    .join(' ') + ' H100'

  const values = steps.map((s) => s.value).sort((a, b) => Number(a) - Number(b))
  const lowest = formatRate(values[0])
  const highest = formatRate(values[values.length - 1])
  const range = lowest === highest ? `${lowest} %` : `от ${lowest} до ${highest} %`

  return (
    <div
      className={styles.plot}
      role="img"
      aria-label={`График ключевой ставки с ${formatDate(first)} по ${formatDate(last)}: ${range}`}
    >
      <svg className={styles.svg} viewBox="0 0 100 100" preserveAspectRatio="none" aria-hidden="true">
        {y.ticks.map((tick) => (
          <line key={tick} className={styles.grid} x1="0" x2="100" y1={toY(tick)} y2={toY(tick)} />
        ))}
        <path className={styles.line} d={path} />
      </svg>
      {y.ticks.map((tick) => (
        <span key={tick} className={styles.yLabel} style={{ top: `${toY(tick)}%` }}>
          {/* \u043d\u0435\u0440\u0430\u0437\u0440\u044b\u0432\u043d\u044b\u0439 \u043f\u0440\u043e\u0431\u0435\u043b: \u00ab%\u00bb \u043d\u0435 \u0434\u043e\u043b\u0436\u0435\u043d \u0443\u0435\u0445\u0430\u0442\u044c \u043e\u0442 \u0447\u0438\u0441\u043b\u0430 \u043d\u0430 \u043d\u043e\u0432\u0443\u044e \u0441\u0442\u0440\u043e\u043a\u0443 */}
          {`${formatRate(String(tick))}\u00a0%`}
        </span>
      ))}
      {xTicks(first, last).map((tick) => (
        <span key={tick.date} className={styles.xLabel} style={{ left: `${toX(tick.date)}%` }}>
          {tick.label}
        </span>
      ))}
    </div>
  )
}
