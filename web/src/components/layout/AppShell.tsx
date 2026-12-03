import { useState, useEffect } from 'react'
import { Link, NavLink, useLocation } from 'react-router-dom'
import { ChevronDownIcon, ChevronRightIcon, CloseIcon, MenuIcon, SignOutIcon, UserIcon } from '@/components/icons'
import { navItems } from '@/config/nav'
import { useAuth } from '@/lib/auth'
import { useQuery } from '@tanstack/react-query'
import { AlertBell } from '@/components/alerts/AlertBell'
import { cn } from '@/lib/utils'
import { updatesApi } from '@/api/updates'

interface SidebarItemProps {
  item: typeof navItems[0]
  isActive?: boolean
  level?: number
}

function SidebarItem({ item, level = 0 }: SidebarItemProps) {
  const location = useLocation()
  const [expanded, setExpanded] = useState(false)
  const hasChildren = item.children && item.children.length > 0
  const isActive = location.pathname === item.path ||
    (hasChildren && item.children?.some(child => location.pathname === child.path))

  useEffect(() => {
    if (isActive && hasChildren) {
      setExpanded(true)
    }
  }, [isActive, hasChildren])

  const Icon = item.icon

  return (
    <div>
      <NavLink
        to={hasChildren ? '#' : item.path}
        onClick={(e) => {
          if (hasChildren) {
            e.preventDefault()
            setExpanded(!expanded)
          }
        }}
        // The current item: ink, weight 560 and a 2 px ink mark at its left;
        // the others in --ink-2. No fill.
        className={cn(
          'relative flex min-h-10 items-center gap-3 px-3 py-2 text-sm transition-colors',
          isActive
            ? 'font-[560] text-ink before:absolute before:inset-y-1 before:left-0 before:w-[2px] before:bg-ink'
            : 'text-ink-2 hover:bg-ink/[.09] hover:text-ink',
          level > 0 && 'ml-6'
        )}
      >
        {Icon && <Icon className="h-4 w-4" />}
        <span className="flex-1">{item.label}</span>
        {hasChildren && (
          <ChevronRightIcon
            className={cn(
              'h-4 w-4 transition-transform',
              expanded && 'rotate-90'
            )}
          />
        )}
      </NavLink>
      {hasChildren && expanded && (
        <div className="mt-1 space-y-1">
          {item.children!.map((child) => (
            <SidebarItem key={child.id} item={child} level={level + 1} />
          ))}
        </div>
      )}
    </div>
  )
}

export function AppShell({ children }: { children?: React.ReactNode }) {
  const [sidebarOpen, setSidebarOpen] = useState(false)
  const [userMenuOpen, setUserMenuOpen] = useState(false)
  const { logout, session } = useAuth()
  // The bell (admins only: the alert API is theirs; F-11).
  const isAdmin = Boolean(session?.user.isAdmin || session?.user.roles?.includes('admin'))
  const { data: version } = useQuery({
    queryKey: ['updates', 'version'],
    queryFn: updatesApi.getVersion,
    staleTime: 10 * 60_000,
  })

  // Close user menu when clicking outside
  useEffect(() => {
    const handleClickOutside = (e: MouseEvent) => {
      const target = e.target as HTMLElement
      if (!target.closest('[data-user-menu]')) {
        setUserMenuOpen(false)
      }
    }
    document.addEventListener('click', handleClickOutside)
    return () => {
      document.removeEventListener('click', handleClickOutside)
    }
  }, [])


  const handleLogout = async () => {
    try {
      await logout()
    } catch (error) {
      console.error('Logout failed:', error)
    }
  }

  return (
    <div className="flex h-screen overflow-hidden bg-background">
      {/* Sidebar */}
      <aside
        className={cn(
          'fixed inset-y-0 left-0 z-50 w-64 transform border-r border-hairline bg-page transition-transform duration-300 ease-in-out lg:relative lg:translate-x-0',
          sidebarOpen ? 'translate-x-0' : '-translate-x-full'
        )}
      >
        <div className="flex h-full flex-col">
          {/* Sidebar Header */}
          <div className="flex h-14 items-center border-b border-hairline px-4">
            {/* The product's name in type (the pixel display face once it is
                issued); the drawn mark waits for the identity step. */}
            <Link to="/" className="pixel-display pixel-24 text-ink">
              nOS
            </Link>
            <button
              onClick={() => setSidebarOpen(false)}
              className="ml-auto lg:hidden"
              aria-label="Close sidebar"
            >
              <CloseIcon className="h-5 w-5" />
            </button>
          </div>

          {/* Sidebar Navigation */}
          <nav className="min-h-0 flex-1 space-y-1 overflow-y-auto p-4" aria-label="Main">
            {navItems.map((item) => (
              <SidebarItem key={item.id} item={item} />
            ))}
          </nav>

          {/* The version this system really runs (the Updates page's source). */}
          {version?.nosd_version && (
            <div className="border-t border-hairline p-4 font-mono text-xs text-ink-2">
              nOS {version.nosd_version}
            </div>
          )}
        </div>
      </aside>

      {/* Main Content */}
      <div className="flex flex-1 flex-col overflow-hidden">
        {/* Header */}
        <header className="flex h-14 items-center justify-between border-b border-hairline bg-page px-4">
          <button
            onClick={() => setSidebarOpen(true)}
            className="lg:hidden"
            aria-label="Open sidebar"
          >
            <MenuIcon className="h-5 w-5" />
          </button>

          <div className="flex-1" />

          <div className="flex items-center gap-4">
            {isAdmin && <AlertBell />}

            {/* User Menu */}
            <div className="relative" data-user-menu>
              <button
                onClick={() => setUserMenuOpen(!userMenuOpen)}
                className="flex items-center gap-2 p-2 text-sm text-ink-2 hover:bg-ink/[.09] hover:text-ink"
                aria-label="User menu"
              >
                <UserIcon className="h-4 w-4" />
                {session?.user && <span>{session.user.username}</span>}
                <ChevronDownIcon className="h-4 w-4" />
              </button>

              {userMenuOpen && (
                <div className="absolute right-0 top-full z-50 mt-2 w-48 border border-edge bg-page">
                  {session?.user && (
                    <div className="border-b border-hairline px-3 py-2">
                      <div className="text-sm font-medium">{session.user.username}</div>
                      <div className="text-xs text-ink-2">
                        {session.user.roles?.includes('admin') ? 'Administrator' : 'User'}
                      </div>
                    </div>
                  )}
                  <div className="p-1">
                    <button
                      onClick={handleLogout}
                      className="flex w-full items-center gap-2 px-3 py-2 text-sm hover:bg-ink/[.09]"
                    >
                      <SignOutIcon className="h-4 w-4" />
                      Sign out
                    </button>
                  </div>
                </div>
              )}
            </div>
          </div>
        </header>

        {/* Page Content */}
        <main className="flex-1 overflow-y-auto p-6">
          {children}
        </main>
      </div>


      {/* Mobile Sidebar Overlay */}
      {sidebarOpen && (
        <div
          className="fixed inset-0 z-40 bg-page/70 lg:hidden"
          onClick={() => setSidebarOpen(false)}
        />
      )}
    </div>
  )
}
