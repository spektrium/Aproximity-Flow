<script setup lang="ts">
import brandMark from '/favicon.svg?inline'
import { useI18n } from 'vue-i18n'
import { GitBranch, Box, Terminal, Rocket, Check, Sun, Moon, Monitor, Layers } from '@lucide/vue'
import { usePreferencesStore } from '../stores/preferences'
import { useSessionStore } from '../stores/session'
import AppButton from '../components/AppButton.vue'
import SourceNotice from '../components/SourceNotice.vue'

const { t } = useI18n()
const preferences = usePreferencesStore()
const session = useSessionStore()
const themes = { light: Sun, dark: Moon, system: Monitor }
const nodes = [
  { x: 86, y: 170, icon: GitBranch },
  { x: 280, y: 66, icon: Terminal },
  { x: 280, y: 274, icon: Check },
  { x: 470, y: 170, icon: Box },
  { x: 660, y: 66, icon: Layers },
  { x: 740, y: 170, icon: Rocket },
]
</script>

<template>
  <main class="auth">
    <div class="auth-brand">
      <img
        :src="brandMark"
        width="36"
        height="36"
        alt=""
      >
      {{ t('shell.name') }}
    </div>
    <div
      class="auth-art"
      aria-hidden="true"
    >
      <div class="auth-copy">
        {{ t('identity.build') }}<br>
        <span>{{ t('identity.deliver') }}</span>
        <p>{{ t('identity.control') }}</p>
      </div>
      <svg
        viewBox="0 0 840 340"
        fill="none"
      >
        <g
          stroke="currentColor"
          stroke-width="2"
        >
          <path
            opacity=".3"
            d="M-50 170H900M470 170H530Q568 170 568 132V104Q568 66 606 66H900M470 170H580Q618 170 618 208V236Q618 274 656 274H900M-20 66H32Q86 66 86 120V170"
          />
          <path
            id="flow"
            d="M86 170H138Q176 170 176 132V104Q176 66 214 66H336Q374 66 374 104V132Q374 170 412 170H740"
          />
          <use
            href="#flow"
            transform="translate(0 340) scale(1 -1)"
            opacity=".55"
          />
          <use
            class="pulse"
            href="#flow"
            stroke-width="5"
            stroke-linecap="round"
            stroke-dasharray="3 850"
          />
        </g>
        <g
          v-for="node in nodes"
          :key="node.x + '-' + node.y"
          :transform="`translate(${node.x} ${node.y})`"
        >
          <rect
            v-if="node.icon === Box"
            x="-54"
            y="-54"
            width="108"
            height="108"
            rx="30"
            fill="currentColor"
            opacity=".14"
          />
          <rect
            x="-33"
            y="-33"
            width="66"
            height="66"
            rx="18"
            stroke="currentColor"
            :fill="node.icon === Box ? 'var(--af-action)' : 'var(--af-surface)'"
          />
          <component
            :is="node.icon"
            x="-15"
            y="-15"
            :size="30"
            :stroke-width="1.7"
            :color="node.icon === Box ? 'white' : 'currentColor'"
          />
        </g>
      </svg>
    </div>
    <div class="auth-tools">
      <div
        role="group"
        :aria-label="t('language.label')"
      >
        <button
          v-for="lang in (['en', 'ru'] as const)"
          :key="lang"
          :aria-pressed="preferences.locale === lang"
          @click="preferences.setLocale(lang)"
        >
          {{ lang.toUpperCase() }}
        </button>
      </div>
      <div
        role="group"
        :aria-label="t('theme.label')"
      >
        <button
          v-for="(icon, name) in themes"
          :key="name"
          :title="t('theme.' + name)"
          :aria-label="t('theme.' + name)"
          :aria-pressed="preferences.theme === name"
          @click="preferences.setTheme(name)"
        >
          <component
            :is="icon"
            :size="17"
          />
        </button>
      </div>
    </div>
    <div class="auth-body">
      <section v-if="session.failure">
        <h1>{{ t('identity.loginTitle') }}</h1>
        <p role="alert">
          {{ t('identity.errors.' + session.failure) }}
        </p>
        <AppButton @click="session.load">
          {{ t('identity.retry') }}
        </AppButton>
      </section>
      <slot v-else>
        <p role="status">
          {{ t('identity.working') }}
        </p>
      </slot>
      <SourceNotice />
    </div>
  </main>
</template>

<style>
.auth {
  height: 100%; overflow: auto; display: grid;
  grid-template-columns: 56% minmax(0, 1fr);
  grid-template-rows: auto 1fr;
  background: var(--af-surface);
  transition: background .2s, color .2s;
}
.auth-brand, .auth-tools { display: flex; align-items: center; gap: 12px; z-index: 1; }
.auth-brand { grid-area: 1 / 1; margin: 36px 12%; font-size: 21px; font-weight: 700; letter-spacing: -.7px; }
.auth-tools { grid-area: 1 / 2; justify-self: end; margin: 36px 8%; }
.auth-tools div { display: flex; padding: 3px; border-radius: 9px; background: var(--af-subtle); }
.auth-tools button, .auth-eye {
  display: grid; place-items: center; color: var(--af-muted); border-radius: 6px;
  height: 32px; width: 36px; cursor: pointer; font-size: 12px; font-weight: 600;
  transition: color .15s, background .15s;
}
.auth-tools button[aria-pressed=true] { color: var(--af-primary); background: var(--af-surface); box-shadow: var(--af-panel-shadow); }
.auth button:hover { color: var(--af-primary); }
.auth-art {
  grid-area: 1 / 1 / 3; position: relative; overflow: hidden;
  display: flex; flex-direction: column; justify-content: center;
  background: radial-gradient(ellipse at 55% 72%, color-mix(in srgb, var(--af-primary) 16%, transparent), transparent 68%), var(--af-bg);
}
.auth-art::before {
  content: ""; position: absolute; inset: 0;
  background: radial-gradient(var(--af-primary) 1px, transparent 1px) center / 24px 24px;
  opacity: .21; mask-image: linear-gradient(transparent 25%, black 70%, transparent);
}
.auth-copy { position: relative; margin: 110px 8% 5vh 12%; font-size: clamp(36px, 3.65vw, 88px); font-weight: 700; line-height: 1.09; letter-spacing: -.055em; }
.auth-copy span, .auth-art > svg { color: var(--af-primary); }
.auth-copy p { margin: 24px 0 0; font-size: clamp(16px, 1.15vw, 24px); font-weight: 400; line-height: 1.5; letter-spacing: -.02em; color: var(--af-muted); }
.auth-art > svg { width: 100%; position: relative; }
.pulse { stroke: var(--af-running); animation: traverse 7s linear infinite; }
@keyframes traverse { to { stroke-dashoffset: -853; } }
.auth-body { grid-area: 2 / 2; align-self: center; margin: 20px auto clamp(36px, 12vh, 160px); width: min(80%, 390px); }
.auth-body section, .auth-body [role=alert] { animation: appear .24s ease-out; }
@keyframes appear { from { opacity: .4; transform: translateY(4px); } }
.auth-body h1 { font-size: clamp(24px, 1.65vw, 30px); letter-spacing: -.04em; font-weight: 700; line-height: 1.25; text-wrap: balance; }
.auth-body form { margin-top: 30px; }
.auth-body .field { font-weight: 550; gap: 8px; margin-bottom: 20px; }
.auth-body .field input {
  min-width: 0; height: 46px; padding: 0 14px; font-size: 16px; font-weight: 400;
  background: var(--af-bg); border-color: color-mix(in srgb, var(--af-muted) 32%, var(--af-surface));
  transition: background .2s, border-color .15s;
}
.auth-body .field input:focus { border-color: var(--af-primary); background: var(--af-surface); }
.auth-body .btn { width: 100%; height: 46px; font-size: 15px; border-radius: 8px; }
.auth-body .btn:hover { color: white; filter: brightness(1.06); }
.auth-body .check { display: flex; align-items: center; gap: 9px; margin: 0 0 24px; cursor: pointer; }
.auth-body .check input { accent-color: var(--af-action); width: 16px; height: 16px; }
.auth-body [role=alert], .auth-body [role=status] { margin: 18px 0; color: var(--af-muted); }
.auth-body [role=alert] { color: var(--af-error); }
.auth-feedback { min-height: 58px; padding-top: 16px; }
.auth-feedback [role=alert] { margin: 0; }
.auth-body a { display: inline-block; margin-top: 18px; color: var(--af-primary); }
.auth-password { position: relative; }
.auth-password .field input { padding-right: 50px; }
.auth-eye { position: absolute; right: 4px; top: 31px; height: 40px; width: 40px; }
.auth-setup .caption { margin: 0 0 16px; }
.auth-setup .field { margin-bottom: 12px; gap: 4px; }
.auth-setup .field input { height: 40px; }
@media (max-width: 900px) {
  .auth { display: flex; flex-direction: column; padding: 24px; }
  .auth-art { display: none; }
  .auth-brand, .auth-tools { margin: 0 auto 24px; }
  .auth-body { width: min(100%, 390px); margin: auto; padding: 20px 0 48px; }
}
@media (prefers-reduced-motion: reduce) {
  .auth, .auth * { animation: none !important; transition: none !important; }
}
</style>
