import { Menu } from '@base-ui/react/menu'
import { cn } from '@/lib/utils'

export const DropdownMenu = Menu.Root

export function DropdownMenuTrigger(props: Menu.Trigger.Props) {
  return <Menu.Trigger data-slot="dropdown-menu-trigger" {...props} />
}

export function DropdownMenuContent({ className, ...props }: Menu.Popup.Props) {
  return (
    <Menu.Portal>
      <Menu.Positioner align="start" sideOffset={4} className="z-50">
        <Menu.Popup
          data-slot="dropdown-menu-content"
          className={cn(
            'max-h-(--available-height) origin-(--transform-origin) overflow-y-auto rounded-lg border border-foreground bg-popover p-1 text-popover-foreground outline-none transition-[transform,opacity] duration-150 ease-[cubic-bezier(.23,1,.32,1)] data-ending-style:opacity-0 data-starting-style:scale-97 data-starting-style:opacity-0 data-instant:transition-none',
            className,
          )}
          {...props}
        />
      </Menu.Positioner>
    </Menu.Portal>
  )
}

export function DropdownMenuItem({ className, ...props }: Menu.Item.Props) {
  return (
    <Menu.Item
      data-slot="dropdown-menu-item"
      className={cn(
        'flex min-h-9 cursor-pointer items-center rounded-md px-2.5 text-sm outline-none select-none data-disabled:cursor-not-allowed data-disabled:text-muted-foreground data-highlighted:bg-primary data-highlighted:text-primary-foreground data-disabled:data-highlighted:bg-disabled data-disabled:data-highlighted:text-muted-foreground pointer-coarse:min-h-11',
        className,
      )}
      {...props}
    />
  )
}
