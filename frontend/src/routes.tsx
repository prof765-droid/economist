import type { RouteObject } from 'react-router'
import { Layout } from './components/Layout'
import { CalculatorPage } from './pages/CalculatorPage'
import { NotFoundPage } from './pages/NotFoundPage'
import { RatesPage } from './pages/RatesPage'
import { SavedCalculationPage } from './pages/SavedCalculationPage'

// Отдельно от App: тесты собирают из этого же списка роутер в памяти и проверяют настоящие маршруты, а не копию
export const routes: RouteObject[] = [
  {
    element: <Layout />,
    children: [
      { path: '/', element: <CalculatorPage /> },
      { path: '/c/:id', element: <SavedCalculationPage /> },
      { path: '/rates', element: <RatesPage /> },
      { path: '*', element: <NotFoundPage /> },
    ],
  },
]
