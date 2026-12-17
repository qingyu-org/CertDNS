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
      const res = await listZones({ page: 1, perPage: 50, sortBy: "name", sortOrder: "asc" });
      set({ zones: res.items ?? [], loaded: true });
    } catch {
      // Sidebar entries are best-effort; pages surface detailed errors.
      set({ loaded: true });
    } finally {
      set({ loading: false });
    }
  },
}));
