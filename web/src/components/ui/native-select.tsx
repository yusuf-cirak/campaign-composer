import type { ComponentProps } from 'react'
import { cn } from '@/lib/utils'

/** The browser's own list: it needs no script for the keyboard, and it fits a phone. */
export function NativeSelect({ className, ...props }: ComponentProps<'select'>) {
  return (
    <select
      data-slot="native-select"
      className={cn(
        'min-h-10 max-w-full cursor-pointer rounded-lg border border-input bg-background px-2 text-sm focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring disabled:cursor-not-allowed disabled:bg-disabled pointer-coarse:min-h-11',
        className,
      )}
      {...props}
    />
  )
}
