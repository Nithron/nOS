import { type ClassValue, clsx } from 'clsx'
import { twMerge } from 'tailwind-merge'

export function cn(...inputs: ClassValue[]) {
	return twMerge(clsx(inputs))
}

/**
 * A panel's classes without corners, shadows or a fill of its own: panels
 * are square, on the ground, parted by hairlines (docs/dev/ui-identity-proposal.md).
 */
export function flatPanel(className?: string): string | undefined {
	return className
		?.replace(/(?<![\w-])(?:[\w-]+:)*(?:rounded(?:-[\w-]+)?|shadow(?:-[\w-]+)?|bg-card|bg-muted(?:\/\d+)?|bg-gradient-[\w-]+)(?![\w-])/g, '') // ui-check: pattern
		.replace(/\s+/g, ' ')
		.trim()
}

// One copy of each, in lib/format (pre-v1 issue 112).
export { formatBytes } from '@/lib/format'
