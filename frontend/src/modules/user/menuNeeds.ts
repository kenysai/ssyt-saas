import type { MenuDef } from './api'

export interface MissingNeed {
  menu: MenuDef
  anyOf: string[] // the role holds none of these, and the page behind the menu needs one of them
}

// Menus the role shows whose page cannot load fully because the role lacks the permission it reads with.
// A menu only decides what is shown; the data comes from the permissions, so the two have to agree.
export function missingNeeds(menus: MenuDef[], menuCodes: string[], permissionCodes: string[]): MissingNeed[] {
  const held = new Set(permissionCodes)
  const out: MissingNeed[] = []
  for (const menu of menus) {
    if (!menuCodes.includes(menu.code)) continue
    for (const anyOf of menu.needs ?? []) {
      if (!anyOf.some((p) => held.has(p))) out.push({ menu, anyOf })
    }
  }
  return out
}
