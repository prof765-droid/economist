import { NavLink, Outlet } from 'react-router'
import styles from './Layout.module.css'

// Шапка общая для всех страниц: layout-маршрут в routes.tsx, страницы рисуются в Outlet
export function Layout() {
  return (
    <>
      <header className={styles.header}>
        <nav className={styles.nav} aria-label="Разделы">
          {/* end: иначе «/» совпадает с любым адресом и вкладка калькулятора горит всегда */}
          <NavLink className={tabClass} to="/" end>
            Ипотечный калькулятор
          </NavLink>
          <NavLink className={tabClass} to="/rates">
            Ставка ЦБ
          </NavLink>
        </nav>
      </header>
      <Outlet />
    </>
  )
}

function tabClass({ isActive }: { isActive: boolean }): string {
  return isActive ? `${styles.tab} ${styles.active}` : styles.tab
}
