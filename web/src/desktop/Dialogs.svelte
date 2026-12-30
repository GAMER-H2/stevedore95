<script lang="ts">
  import { dialogs, type Dialog } from '../lib/dialogs.svelte'
  import { leave } from '../lib/look/motion'
  import { play } from '../lib/sounds.svelte'
  import Icon from '../ui/Icon.svelte'
  function autofocus(el: HTMLElement) {
    const input = el.querySelector<HTMLInputElement>('input:not([type=checkbox])')
    if (input) input.select()
    else el.querySelector('button')?.focus()
  }
  function key(e: KeyboardEvent, d: Dialog) {
    e.stopPropagation()
    if (e.key === 'Escape') d.resolve(null)
    if (e.key === 'Enter' && (e.target as HTMLElement).tagName === 'INPUT') d.resolve(d.buttons[0]!)
  }
</script>

<!-- One that is on its way out keeps its own texts and buttons. -->
{#each dialogs.list.slice(-1) as top (top.id)}
  <!-- svelte-ignore a11y_no_static_element_interactions, a11y_no_noninteractive_element_interactions -->
  <div class="shade" onpointerdown={(e) => e.target === e.currentTarget && (e.preventDefault(), play('beep'))}>
    <div class="box dialog" out:leave|global role="alertdialog" aria-label={top.title} tabindex="-1" {@attach autofocus} onkeydown={(e) => key(e, top)}>
      <div class="title">{top.title}</div>
      <div class="main">
        <Icon name={top.icon} size={32} />
        <div class="grow">
          <div class="msg selectable">{top.message}</div>
          {#if top.input}<input {...{ type: top.input.password ? 'password' : 'text' }} aria-label={top.title} bind:value={top.input.value} style="width: 100%; margin-top: 8px" />{/if}
          {#if top.check}<label class="check" style="margin-top: 12px"><input type="checkbox" bind:checked={top.check.value} />{top.check.label}</label>{/if}
        </div>
      </div>
      <div class="row buttons">
        {#each top.buttons as b, i (b)}<button class={{ default: i === 0 }} onclick={() => top.resolve(b)}>{b}</button>{/each}
      </div>
    </div>
  </div>
{/each}

<style>
  .shade { position: fixed; inset: 0; z-index: 90000; display: grid; place-items: center; }
  .box { width: max-content; min-width: 260px; max-width: min(440px, 96vw); padding: 3px; background: var(--face); box-shadow: var(--window); outline: 0; }
  .title { padding: 2px 4px; background: var(--title); color: var(--title-text); font-weight: 700; }
  .main { display: flex; gap: 14px; padding: 14px 12px 6px; }
  .msg { white-space: pre-line; overflow-wrap: anywhere; max-height: 50vh; overflow: auto; padding-top: 4px; }
  .buttons { justify-content: center; padding: 10px; }
</style>
