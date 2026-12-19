import { create } from "zustand";

import { listZones } from "@/api/dns";
import { type DnsZone } from "@/domain/dns";

interface DnsSidebarState {
  zones: DnsZone[];
  loading: boolean;
  loaded: boolean;
  refresh: () => Promise<void>;
}

export const useDnsSidebarStore = create<DnsSidebarState>((set, get) => ({
  zones: [],
  loading: false,
  loaded: false,

  refresh: async () => {
    if (get().loading) {
      return;
    }
    set({ loading: true });
    try {
      const perPage = 200;
      const all: DnsZone[] = [];
      for (let page = 1; page <= 50; page++) {
        const res = await listZones({ page, perPage, sortBy: "name", sortOrder: "asc" });
        const items = res.items ?? [];
        all.push(...items);
        const total = res.totalItems ?? all.length;
        if (items.length < perPage || all.length >= total || page >= (res.totalPages || page)) {
          break;
        }
      }
      set({ zones: all, loaded: true });
    } catch {
      // Sidebar entries are best-effort; pages surface detailed errors.
      set({ loaded: true });
    } finally {
      set({ loading: false });
    }
  },
}));
