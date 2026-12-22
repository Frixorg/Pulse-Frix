<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from "vue";
import { api } from "@/api/client";
import type { TelegramOperator } from "@/api/types";
import { errorText } from "@/lib/runs";
import SideDrawer from "@/components/SideDrawer.vue";

// Ties this person's Telegram account to their Pulse account, so the bot knows
// who is asking.
defineProps<{ count: number }>();
const emit = defineEmits<{ (e: "close"): void }>();

const op = ref<TelegramOperator | null>(null);
const invite = ref("");
const busy = ref(false);
const error = ref("");
let timer: number | undefined;

async function run(fn: () => Promise<TelegramOperator>) {
  if (busy.value) return;
  busy.value = true;
  error.value = "";
  try {
    op.value = await fn();
    invite.value = op.value.invite_url ?? "";
    if (invite.value) watchFor(op.value.linked_at);
  } catch (e) {
    error.value = errorText(e, "Something went wrong. Try again.");
  } finally {
    busy.value = false;
  }
}
// Until the person has pressed Start in Telegram.
function watchFor(before?: string) {
  clearTimeout(timer);
  timer = window.setTimeout(async () => {
    try {
      const next = await api.telegramOperator();
      if (next.linked_at && next.linked_at !== before) {
        op.value = next;
        invite.value = "";
        return;
      }
    } catch {
      /* try again */
    }
    if (invite.value) watchFor(before);
  }, 2500);
}
onMounted(() => run(api.telegramOperator));
onBeforeUnmount(() => {
  invite.value = "";
  clearTimeout(timer);
});
</script>

<template>
  <SideDrawer title="Use from Telegram" @close="emit('close')">
    <p v-if="error" class="err" role="alert">{{ error }}</p>
    <template v-if="op && !op.configured">
      <p>No bot is set up on this Pulse server yet. Add <code>TELEGRAM_BOT_TOKEN</code> to its <code>.env</code> file and deploy again.</p>
    </template>
    <template v-else-if="op">
      <div class="chat" aria-hidden="true">
        <div class="me">/routines</div>
        <div class="bot">What should I run?<i>⚡ Redeploy my site</i></div>
        <div class="bot">⚙️ Redeploy my site<br />✅ Pull the latest code<br />◓ Deploy<br />▰▰▰▰▰▰▱▱▱▱▱▱ 1/2</div>
        <div class="bot">🎉 <b>Redeploy my site is done</b></div>
      </div>

      <template v-if="op.linked_at && !invite">
        <p class="ok"><b>Linked to {{ op.name }}</b><br />Open the bot and send <code>/routines</code>.</p>
        <p v-if="!count" class="dim">No routine is allowed from Telegram yet. Turn it on in a routine's settings.</p>
        <div class="end">
          <a class="btn btn-primary" :href="`https://t.me/${op.bot_username}`" target="_blank" rel="noopener">Open @{{ op.bot_username }}</a>
          <button type="button" class="btn btn-ghost" :disabled="busy" @click="run(api.unlinkTelegramOperator)">Unlink</button>
        </div>
      </template>
      <template v-else-if="invite">
        <p><b>Open the bot and press Start.</b> The link works once, for 15 minutes. Do not share it: it links whoever opens it to your account.</p>
        <div class="end">
          <a class="btn btn-primary" :href="invite" target="_blank" rel="noopener">Open @{{ op.bot_username }}</a>
        </div>
        <p class="dim wait"><i></i>Waiting for you in Telegram</p>
      </template>
      <template v-else>
        <p>Link your Telegram account, then pick a routine in the bot, watch it run, and get a message when it is done.</p>
        <div class="end">
          <button type="button" class="btn btn-primary" :disabled="busy" @click="run(api.inviteTelegramOperator)">Link my Telegram</button>
        </div>
        <p class="dim">Only your private chat with the bot can do this. Members of the alerts channel cannot run anything.</p>
      </template>
    </template>
  </SideDrawer>
</template>

<style scoped>
p {
  margin: 0 0 14px;
  font-size: 13.5px;
  line-height: 1.6;
}
.dim {
  font-size: 12.5px;
  color: var(--pulse-text-muted);
}
.err {
  color: var(--pulse-down);
}
.chat {
  display: grid;
  gap: 8px;
  margin-bottom: 22px;
  padding: 16px;
  border-radius: 14px;
  background: var(--pulse-solid-2);
  font-size: 12.5px;
  line-height: 1.6;
}
.chat div {
  max-width: 85%;
  padding: 8px 12px;
  border-radius: 14px;
}
.me {
  justify-self: end;
  background: color-mix(in srgb, #2aabee 30%, var(--pulse-solid));
}
.bot {
  justify-self: start;
  background: var(--pulse-solid);
  border: 1px solid var(--pulse-border);
}
.bot i {
  display: block;
  margin-top: 6px;
  padding: 5px 12px;
  border-radius: 8px;
  background: color-mix(in srgb, #2aabee 16%, transparent);
  font-style: normal;
  text-align: center;
}
.end {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
  margin-bottom: 16px;
}
.btn {
  min-height: 42px;
}
.wait {
  display: flex;
  align-items: center;
  gap: 10px;
}
.wait i {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: #2aabee;
  animation: beat 1.4s ease-out infinite;
}
@keyframes beat {
  from {
    box-shadow: 0 0 0 0 rgba(42, 171, 238, 0.6);
  }
  to {
    box-shadow: 0 0 0 9px transparent;
  }
}
@media (prefers-reduced-motion: reduce) {
  .wait i {
    animation: none;
  }
}
</style>
