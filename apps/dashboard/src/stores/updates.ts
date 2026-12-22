import { defineStore } from "pinia";
import { api } from "@/api/client";
import type { Updates } from "@/api/types";

interface UpdatesState {
  data: Updates | null;
  /** The version this page was loaded from, to notice when Pulse was replaced. */
  opened: string;
  failed: boolean;
}

export const useUpdatesStore = defineStore("updates", {
  state: (): UpdatesState => ({ data: null, opened: "", failed: false }),
  getters: {
    pending: (s) => s.data?.servers.some((x) => x.outdated) ?? false,
    running: (s) => s.data?.servers.some((x) => x.run?.status === "running") ?? false,
    replaced: (s) => !!s.data && s.data.current !== s.opened,
  },
  actions: {
    async load(check = false) {
      try {
        this.data = check ? await api.checkUpdates() : await api.updates();
        this.opened ||= this.data.current;
        this.failed = false;
      } catch {
        // Pulse is away for a moment while it replaces itself.
        this.failed = true;
      }
    },
  },
});
