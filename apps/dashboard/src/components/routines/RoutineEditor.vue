<script setup lang="ts">
import { computed, reactive, ref } from "vue";
import { api } from "@/api/client";
import type { Routine, RoutineFolder, RoutineInput } from "@/api/types";
import { errorText } from "@/lib/runs";
import SideDrawer from "@/components/SideDrawer.vue";
import ToggleSwitch from "@/components/ToggleSwitch.vue";

const props = defineProps<{ serverId: string; routine?: Routine; draft?: Partial<RoutineInput>; folders: RoutineFolder[]; user?: string }>();
const emit = defineEmits<{ (e: "close"): void; (e: "saved"): void }>();

const start: RoutineInput = {
  name: "",
  dir: "",
  steps: [{ name: "", run: "" }],
  telegram: true,
  timeout_minutes: 20,
  ...props.draft,
  ...props.routine,
};
let key = 0;
const f = reactive({ ...start, steps: start.steps.map((s) => ({ ...s, id: key++ })) });
const busy = ref("");
const error = ref("");
const sure = ref(false);

const full = computed(() => {
  const d = f.dir.trim();
  if (d.startsWith("/")) return "";
  return `Relative to the home folder of ${props.user ?? "the user Pulse signs in as"}.`;
});
const valid = computed(() => !!f.name.trim() && f.steps.some((s) => s.run.trim()));

function add() {
  f.steps.push({ id: key++, name: "", run: "" });
}
function move(i: number, by: number) {
  const [s] = f.steps.splice(i, 1);
  f.steps.splice(i + by, 0, s);
}
async function save() {
  if (busy.value || !valid.value) return;
  busy.value = "save";
  error.value = "";
  const body: RoutineInput = {
    name: f.name,
    dir: f.dir,
    telegram: f.telegram,
    timeout_minutes: Number(f.timeout_minutes) || 20,
    steps: f.steps.filter((s) => s.run.trim()).map(({ name, run }) => ({ name, run })),
  };
  try {
    if (props.routine) await api.updateRoutine(props.routine.id, body);
    else await api.createRoutine(props.serverId, body);
    emit("saved");
  } catch (e) {
    error.value = errorText(e, "Could not save the routine.");
  } finally {
    busy.value = "";
  }
}
async function remove() {
  if (!props.routine || busy.value) return;
  busy.value = "delete";
  try {
    await api.deleteRoutine(props.routine.id);
    emit("saved");
  } catch (e) {
    error.value = errorText(e, "Could not delete the routine.");
    busy.value = "";
  }
}
</script>

<template>
  <SideDrawer :title="routine ? 'Edit routine' : 'New routine'" @close="emit('close')">
    <form @submit.prevent="save">
      <label class="field">
        <span>Name</span>
        <input v-model="f.name" class="input" maxlength="60" placeholder="Redeploy my site" required />
      </label>
      <label class="field">
        <span>Folder</span>
        <input v-model="f.dir" class="input" list="routine-folders" placeholder="apps/my-site" autocapitalize="off" autocorrect="off" spellcheck="false" />
        <datalist id="routine-folders"><option v-for="d in folders" :key="d.path" :value="d.path" /></datalist>
        <small v-if="full">{{ full }}</small>
      </label>

      <fieldset>
        <legend>Steps</legend>
        <p class="hint">They run in order, each starting in the folder above. If one fails, the rest do not run.</p>
        <TransitionGroup name="step" tag="ol">
          <li v-for="(s, i) in f.steps" :key="s.id">
            <span class="n">{{ i + 1 }}</span>
            <div class="in">
              <textarea v-model="s.run" class="input cmd" :rows="Math.min(8, s.run.split('\n').length)" :aria-label="`Command of step ${i + 1}`" placeholder="git pull" autocapitalize="off" autocorrect="off" spellcheck="false"></textarea>
              <input v-model="s.name" class="input" maxlength="60" :aria-label="`Name of step ${i + 1}`" placeholder="Name, if the command does not say it" />
            </div>
            <div class="tools">
              <button type="button" :disabled="i === 0" :aria-label="`Move step ${i + 1} up`" @click="move(i, -1)"><svg viewBox="0 0 24 24"><path d="m6 15 6-6 6 6" /></svg></button>
              <button type="button" :disabled="i === f.steps.length - 1" :aria-label="`Move step ${i + 1} down`" @click="move(i, 1)"><svg viewBox="0 0 24 24"><path d="m6 9 6 6 6-6" /></svg></button>
              <button type="button" :disabled="f.steps.length === 1" :aria-label="`Remove step ${i + 1}`" @click="f.steps.splice(i, 1)"><svg viewBox="0 0 24 24"><path d="M6 6l12 12M18 6L6 18" /></svg></button>
            </div>
          </li>
        </TransitionGroup>
        <button v-if="f.steps.length < 12" type="button" class="add" @click="add">Add a step</button>
        <p class="hint">Nobody can answer questions while a routine runs, so use flags such as <code>-y</code> where a command would ask.</p>
      </fieldset>

      <div class="row">
        <div><b>Allow from Telegram</b><small>People who linked their Telegram can run it from the bot.</small></div>
        <ToggleSwitch v-model="f.telegram" label="Allow from Telegram" />
      </div>
      <label class="row">
        <div><b>Time limit</b><small>Pulse stops it after this many minutes.</small></div>
        <input v-model="f.timeout_minutes" class="input mins" type="number" min="1" max="120" inputmode="numeric" />
      </label>

      <p v-if="error" class="err" role="alert">{{ error }}</p>
      <div class="end">
        <button type="submit" class="btn btn-primary" :disabled="!valid || !!busy">{{ busy === "save" ? "Saving…" : "Save routine" }}</button>
        <template v-if="routine">
          <button v-if="!sure" type="button" class="btn btn-ghost" @click="sure = true">Delete</button>
          <button v-else type="button" class="btn btn-danger" :disabled="!!busy" @click="remove">Delete for good</button>
        </template>
      </div>
    </form>
  </SideDrawer>
</template>

<style scoped>
.field {
  display: block;
  margin-bottom: 18px;
}
.field > span,
legend {
  display: block;
  margin-bottom: 6px;
  font-size: 13px;
  font-weight: 700;
}
small,
.hint {
  display: block;
  margin: 6px 0 0;
  font-size: 12px;
  line-height: 1.5;
  color: var(--pulse-text-muted);
}
fieldset {
  min-width: 0;
  margin: 0 0 8px;
  padding: 0;
  border: 0;
}
ol {
  position: relative;
  margin: 12px 0 10px;
  padding: 0;
  list-style: none;
}
li {
  display: flex;
  gap: 10px;
  margin-bottom: 14px;
}
.n {
  display: grid;
  place-items: center;
  width: 24px;
  height: 24px;
  margin-top: 7px;
  flex-shrink: 0;
  border-radius: 50%;
  background: var(--pulse-surface-2);
  font-size: 12px;
  font-weight: 700;
}
.in {
  flex: 1;
  min-width: 0;
}
.cmd {
  display: block;
  resize: vertical;
  border-radius: 8px 8px 0 0;
  line-height: 1.5;
  font-variant-ligatures: none;
}
.cmd + .input {
  border-top: 0;
  border-radius: 0 0 8px 8px;
  font-size: 12px;
}
.tools {
  display: flex;
  flex-direction: column;
}
.tools button {
  display: grid;
  place-items: center;
  width: 30px;
  height: 26px;
  border: 0;
  border-radius: 7px;
  background: none;
  color: var(--pulse-text-muted);
  cursor: pointer;
}
.tools button:hover:not(:disabled) {
  background: var(--pulse-surface-2);
  color: var(--pulse-text);
}
.tools button:disabled {
  opacity: 0.3;
}
.tools svg {
  width: 15px;
  height: 15px;
  fill: none;
  stroke: currentColor;
  stroke-width: 2;
  stroke-linecap: round;
  stroke-linejoin: round;
}
.add {
  width: 100%;
  min-height: 40px;
  border: 1px dashed color-mix(in srgb, var(--pulse-text-muted) 50%, transparent);
  border-radius: 10px;
  background: none;
  color: var(--pulse-text);
  font: inherit;
  font-size: 13px;
  cursor: pointer;
}
.add:hover {
  border-color: var(--pulse-accent);
}
.row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  padding: 14px 0;
  border-top: 1px solid var(--pulse-border);
  font-size: 13px;
}
.row small {
  margin-top: 3px;
}
fieldset + .row {
  margin-top: 18px;
}
.mins {
  width: 76px;
  flex-shrink: 0;
}
.err {
  margin: 8px 0 0;
  font-size: 13px;
  color: var(--pulse-down);
}
.end {
  display: flex;
  gap: 10px;
  margin-top: 16px;
}
.end .btn {
  min-height: 42px;
}
.btn:disabled {
  opacity: 0.5;
}
:root.light .btn-danger {
  color: var(--pulse-down);
}
.step-move,
.step-enter-active {
  transition: transform 0.22s ease, opacity 0.22s ease;
}
.step-enter-from {
  opacity: 0;
  transform: translateY(-8px);
}
@media (prefers-reduced-motion: reduce) {
  .step-move,
  .step-enter-active {
    transition: none;
  }
}
</style>
