import { defineStore } from "pinia";
import { api } from "@/api/client";
import type { Server } from "@/api/types";
import { getPref, setPref } from "@/lib/prefs";

interface ServersState {
  list: Server[];
  loading: boolean;
  /** The account has answered at least once, so an empty list means "none". */
  loaded: boolean;
  error: string | null;
  selectedId: string | null;
}

export const useServersStore = defineStore("servers", {
  state: (): ServersState => ({ list: [], loading: false, loaded: false, error: null, selectedId: null }),
  getters: {
    selected: (s) => s.list.find((x) => x.id === s.selectedId) ?? s.list[0] ?? null,
  },
  actions: {
    async load() {
      this.loading = true;
      this.error = null;
      try {
        const page = await api.servers();
        this.list = page.data;
        this.loaded = true;
        // The server they last looked at, on whichever device that was.
        const last = this.list.find((s) => s.id === getPref("server"));
        if (!this.selectedId && this.list.length) this.selectedId = (last ?? this.list[0]).id;
      } catch (e) {
        this.error = e instanceof Error ? e.message : "failed to load servers";
      } finally {
        this.loading = false;
      }
    },
    select(id: string) {
      this.selectedId = id;
      setPref("server", id);
    },
    replace(server: Server) {
      this.list = this.list.map((s) => (s.id === server.id ? server : s));
    },
    async remove(id: string) {
      await api.deleteServer(id);
      this.list = this.list.filter((s) => s.id !== id);
      if (this.selectedId === id) this.selectedId = this.list[0]?.id ?? null;
    },
  },
});
